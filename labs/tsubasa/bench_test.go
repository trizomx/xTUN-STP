package split

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"

	"github.com/trizomx/xtun/internal/link"
	"io"
	prng "math/rand"
	"net"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

var lossSeed = flag.Int64("loss-seed", 712, "seed for independent return packet loss")

const ms = time.Millisecond

func addr(u *net.UDPConn) *net.UDPAddr { return u.LocalAddr().(*net.UDPAddr) }
func socket(t *testing.T) *net.UDPConn {
	u, e := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { u.Close() })
	if e = u.SetReadBuffer(2 << 20); e != nil {
		t.Fatal(e)
	}
	return u
}

type path struct {
	bytes, packets, drops atomic.Int64
}
type packet struct {
	at time.Time
	b  []byte
}

func (p *path) pipe(ctx context.Context, mbps, loss int, read func([]byte) (int, error), write func([]byte) error) {
	q := make(chan packet, 8192)
	go func() {
		defer close(q)
		rng := prng.New(prng.NewSource(*lossSeed))
		var next time.Time
		buf := make([]byte, 65535)
		for {
			n, e := read(buf)
			if e != nil {
				return
			}
			now := time.Now()
			if next.Before(now) {
				next = now
			}
			overhead := 48
			if mbps == 7 {
				overhead = 0
			}
			next = next.Add(time.Duration((n + overhead) * 8000 / mbps))
			p.bytes.Add(int64(n + overhead))
			p.packets.Add(1)
			if rng.Intn(100) < loss {
				p.drops.Add(1)
				continue
			}
			select {
			case q <- packet{next.Add(20 * ms), slices.Clone(buf[:n])}:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		for pkt := range q {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(time.Until(pkt.at))
			if write(pkt.b) != nil {
				return
			}
		}
	}()
}
func setup(t *testing.T, mode string, loss int) (app, backend *net.UDPConn, up, down *path, target *net.UDPAddr) {
	ctx, cancel := context.WithCancel(t.Context())
	defer t.Cleanup(cancel)
	app, backend = socket(t), socket(t)
	local, server, front, back := socket(t), socket(t), socket(t), socket(t)
	up, down = &path{}, &path{}
	var client atomic.Pointer[net.UDPAddr]
	pin := func(a *net.UDPAddr) bool {
		client.CompareAndSwap(nil, a)
		return client.Load().AddrPort() == a.AddrPort()
	}
	// A is an ordered byte stream with xTUN framing. B carries UDP only.
	ar, aw := io.Pipe()
	br, bw := io.Pipe()
	t.Cleanup(func() { ar.Close(); aw.Close(); br.Close(); bw.Close() })
	go Upload(front, aw, pin)
	up.pipe(ctx, 7, 0, ar.Read, func(b []byte) error { _, e := bw.Write(b); return e })
	go Inject(br, back, addr(server))
	down.pipe(ctx, 200, loss, ReturnReader(back, addr(server)), func(b []byte) error { _, e := front.WriteToUDP(b, client.Load()); return e })
	key := make([]byte, 32)
	rand.Read(key)
	target = addr(local)
	switch mode {
	case "tsu":
		cfg := DatagramConfig(key)
		go RunServer(ctx, server, addr(backend), cfg)
		if _, e := StartClient(ctx, local, addr(front), cfg); e != nil {
			t.Fatal(e)
		}
	case "xtun":
		native(ctx, local, server, addr(app), addr(front), addr(back), addr(backend), key)
	case "raw":
		target = addr(front)
		// One-to-one relay without coding.
		go forward(server, addr(backend), addr(back))
	default:
		t.Fatal(mode)
	}
	if _, e := app.WriteToUDP(append([]byte{4}, make([]byte, 63)...), target); e != nil {
		t.Fatal(e)
	}
	return
}
func forward(s *net.UDPConn, a, b *net.UDPAddr) {
	buf := make([]byte, 65535)
	for {
		n, p, e := s.ReadFromUDP(buf)
		if e != nil {
			return
		}
		dst := a
		if p.AddrPort() == a.AddrPort() {
			dst = b
		}
		if _, e = s.WriteToUDP(buf[:n], dst); e != nil {
			return
		}
	}
}
func native(ctx context.Context, local, server *net.UDPConn, app, front, back, backend *net.UDPAddr, key []byte) {
	opts, _ := link.ParseOptions(nil)
	cache := link.NewCache(key, func(b []byte) error { _, e := server.WriteToUDP(b, back); return e })
	enc := link.NewEncoder(opts, key, cache.Send)
	rx := link.NewARQReceiver(key, opts.Delay)
	go func() {
		b := make([]byte, 65535)
		var tail time.Time
		for {
			d := enc.Deadline()
			if !tail.IsZero() && (d.IsZero() || tail.Before(d)) {
				d = tail
			}
			server.SetReadDeadline(d)
			n, p, e := server.ReadFromUDP(b)
			now := time.Now()
			if e != nil {
				if ne, ok := e.(net.Error); !ok || !ne.Timeout() {
					return
				}
				if !enc.Deadline().IsZero() && !now.Before(enc.Deadline()) {
					if enc.Flush() != nil {
						return
					}
				}
				if !tail.IsZero() && !now.Before(tail) {
					cache.Tail()
					tail = time.Time{}
				}
				continue
			}
			if p.AddrPort() == backend.AddrPort() {
				tail = now.Add(link.TailDelay)
				if enc.Push(b[:n], now) != nil {
					return
				}
				continue
			}
			if n == 0 {
				continue
			}
			switch b[0] {
			case link.Payload:
				server.WriteToUDP(b[1:n], backend)
			case link.Nack:
				cache.Resend(b[1:n], now)
			case link.Feedback:
				var sample link.Sample
				if json.Unmarshal(b[1:n], &sample) == nil {
					enc.Adapt(sample)
				}
			}
		}
	}()
	go func() {
		b := make([]byte, 65535)
		for {
			n, p, e := local.ReadFromUDP(b)
			if e != nil {
				return
			}
			if p.AddrPort() == app.AddrPort() {
				local.WriteToUDP(append([]byte{link.Payload}, b[:n]...), front)
				continue
			}
			if n == 28 && string(b[:4]) == "XT4W" {
				rx.Tail(b[:n], time.Now())
				continue
			}
			for _, v := range rx.Accept(b[:n], time.Now()) {
				local.WriteToUDP(v, app)
			}
		}
	}()
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		wake := rx.Wake
		var timer <-chan time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
				wake = nil
				timer = time.After(6 * ms)
			case now := <-timer:
				ids, more := rx.Requests(now, 40)
				if len(ids) > 0 {
					local.WriteToUDP(append([]byte{link.Nack}, ids...), front)
				}
				if more {
					timer = time.After(6 * ms)
				} else {
					timer = nil
					wake = rx.Wake
				}
			case now := <-tick.C:
				r := rx.Report(now)
				r.RTT = 40
				d, _ := json.Marshal(r)
				local.WriteToUDP(append([]byte{link.Feedback}, d...), front)
			}
		}
	}()
}

func TestSplit(t *testing.T) {
	for _, loss := range []int{0, 1, 3, 5, 10, 15} {
		for _, mode := range []string{"raw", "xtun", "tsu"} {
			t.Run(fmt.Sprintf("%s-%d", mode, loss), func(t *testing.T) {
				app, backend, up, down, target := setup(t, mode, loss)
				buf := make([]byte, 65535)
				backend.SetReadDeadline(time.Now().Add(6 * time.Second))
				_, peer, e := backend.ReadFromUDP(buf)
				if e != nil {
					t.Fatal(e)
				}
				var idle []float64
				for i := range 15 {
					start := time.Now()
					ping := make([]byte, 64)
					ping[0], ping[4] = 4, byte(i)
					app.WriteToUDP(ping, target)
					n, _, e := backend.ReadFromUDP(buf)
					if e != nil {
						t.Fatal(e)
					}
					backend.WriteToUDP(buf[:n], peer)
					app.SetReadDeadline(start.Add(250 * ms))
					if n, e = app.Read(buf); e == nil && n == 64 && buf[4] == byte(i) {
						idle = append(idle, time.Since(start).Seconds()*1e3)
					}
				}
				if len(idle) < 10 {
					t.Fatal("missing probes", len(idle))
				}
				slices.Sort(idle)
				const size = 1200
				const count = 75000
				seen := make([]bool, count)
				delays := make([]float64, 0, count)
				u, d, pk, loss0 := up.bytes.Load(), down.bytes.Load(), down.packets.Load(), down.drops.Load()
				start := time.Now()
				done := make(chan error, 1)
				go func() {
					b := make([]byte, size)
					for i := range count {
						time.Sleep(time.Until(start.Add(time.Duration(i) * 64 * time.Microsecond)))
						binary.BigEndian.PutUint64(b[16:], uint64(i))
						b[0] = 4
						binary.BigEndian.PutUint64(b[8:], uint64(time.Since(start)))
						if _, e := backend.WriteToUDP(b, peer); e != nil {
							done <- e
							return
						}
					}
					done <- nil
				}()
				app.SetReadDeadline(start.Add(6 * time.Second))
				var last time.Duration
				for len(delays) < count {
					n, e := app.Read(buf)
					if e != nil {
						if ne, ok := e.(net.Error); !ok || !ne.Timeout() {
							t.Fatal(e)
						}
						break
					}
					if n != size {
						continue
					}
					i := binary.BigEndian.Uint64(buf[16:])
					if i >= count || seen[i] {
						continue
					}
					seen[i] = true
					last = time.Since(start)
					delays = append(delays, float64(last-time.Duration(binary.BigEndian.Uint64(buf[8:])))/1e6)
				}
				if e := <-done; e != nil {
					t.Fatal(e)
				}
				if len(delays) < count/2 {
					t.Fatal("low delivery", len(delays))
				}
				slices.Sort(delays)
				seconds := max(4.8, last.Seconds())
				onTime, _ := slices.BinarySearch(delays, 100.0)
				fmt.Printf("ONTIME,%s,%d,%d,%d\n", mode, loss, *lossSeed, onTime)
				fmt.Printf("ROW,%s,%d,%.2f,%d,%.2f,%.2f,%.2f,%d,%d,%d,%.3f,%.3f\n", mode, loss, idle[len(idle)/2], len(idle), float64(len(delays)*size*8)/1e6/seconds, delays[len(delays)/2], delays[len(delays)*95/100], count-len(delays), down.packets.Load()-pk, down.drops.Load()-loss0, float64(down.bytes.Load()-d)/float64(len(delays)*size), float64(up.bytes.Load()-u)*8/1e6/seconds)
			})
		}
	}
}
