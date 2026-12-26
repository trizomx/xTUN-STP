package batch

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mipstack"
	"github.com/metacubex/wireguard-go/conn"
	"github.com/metacubex/wireguard-go/device"
	"github.com/metacubex/wireguard-go/tun"
)

type stack struct {
	*mipstack.Stack
	events chan tun.Event
	once   sync.Once
}

func (s *stack) File() *os.File           { return nil }
func (s *stack) Events() <-chan tun.Event { return s.events }
func (s *stack) Close() error             { s.once.Do(func() { close(s.events) }); return s.Stack.Close() }

type bind struct {
	conn.Bind
	u                                    *net.UDPConn
	remote                               *net.UDPAddr
	batch                                int
	queue                                chan []byte
	stop                                 chan struct{}
	mu                                   sync.Mutex
	tx, rx, calls, total, peak, maxBatch atomic.Int64
}

func (b *bind) BatchSize() int { return b.batch }
func (b *bind) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stop != nil {
		close(b.stop)
		b.stop = nil
	}
	return nil
}
func (b *bind) Send(bufs [][]byte, _ conn.Endpoint) error {
	for _, p := range bufs {
		if _, e := b.u.WriteToUDP(p, b.remote); e != nil {
			return e
		}
		b.tx.Add(1)
	}
	return nil
}
func (b *bind) Open(_ uint16) ([]conn.ReceiveFunc, uint16, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	stop := make(chan struct{})
	b.stop = stop
	remote := b.remote.String()
	recv := func(bufs [][]byte, lens []int, eps []conn.Endpoint) (int, error) {
		var p []byte
		select {
		case <-stop:
			return 0, net.ErrClosed
		case p = <-b.queue:
		}
		n := 0
	drain:
		for {
			ep, e := b.ParseEndpoint(remote)
			if e != nil {
				return 0, e
			}
			eps[n] = ep
			lens[n] = copy(bufs[n], p)
			n++
			if n >= len(bufs) {
				break
			}
			select {
			case p = <-b.queue:
			default:
				break drain
			}
		}
		b.calls.Add(1)
		b.total.Add(int64(n))
		if int64(n) > b.maxBatch.Load() {
			b.maxBatch.Store(int64(n))
		}
		return n, nil
	}
	return []conn.ReceiveFunc{recv}, uint16(b.u.LocalAddr().(*net.UDPAddr).Port), nil
}
func (b *bind) pump(ctx context.Context) {
	buf := make([]byte, 2048)
	for {
		n, from, e := b.u.ReadFromUDPAddrPort(buf)
		if e != nil {
			return
		}
		if from != b.remote.AddrPort() {
			continue
		}
		b.rx.Add(1)
		select {
		case b.queue <- slices.Clone(buf[:n]):
		case <-ctx.Done():
			return
		}
		if q := int64(len(b.queue)); q > b.peak.Load() {
			b.peak.Store(q)
		}
	}
}
func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func cpu() float64 {
	var u syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	return float64(u.Utime.Nano()+u.Stime.Nano()) / 1e9
}

// Use the same IP stacks, UDP sockets and single-packet receiver without WG.
func bypass(t *testing.T, src, dst *stack, a, b *bind) {
	f, _, e := b.Open(0)
	check(t, e)
	go func() {
		p := [][]byte{make([]byte, 2048)}
		sizes := []int{0}
		for {
			_, e := src.Read(p, sizes, 0)
			if e != nil {
				return
			}
			if a.Send([][]byte{p[0][:sizes[0]]}, nil) != nil {
				return
			}
		}
	}()
	go func() {
		p := [][]byte{make([]byte, 2048)}
		sizes := []int{0}
		ep := make([]conn.Endpoint, 1)
		for {
			_, e := f[0](p, sizes, ep)
			if e != nil {
				return
			}
			if _, e = dst.Write([][]byte{p[0][:sizes[0]]}, 0); e != nil {
				return
			}
		}
	}()
}
func run(t *testing.T, round, batch int) {
	ctx, cancel := context.WithCancel(t.Context())
	var bs [2]*bind
	var stacks [2]*stack
	var keys [2]*ecdh.PrivateKey
	var ips [2]netip.AddrPort
	for i := range bs {
		ip := netip.AddrFrom4([4]byte{10, 99, 1, byte(i + 1)})
		ips[i] = netip.AddrPortFrom(ip, 9000)
		s, e := mipstack.New(mipstack.Config{LocalAddresses: []netip.Prefix{netip.PrefixFrom(ip, 32)}, MTU: 1360})
		check(t, e)
		check(t, s.Start())
		stacks[i] = &stack{Stack: s, events: make(chan tun.Event)}
		u, e := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
		check(t, e)
		defer u.Close()
		check(t, u.SetReadBuffer(512<<10))
		bs[i] = &bind{Bind: conn.NewStdNetBind(), u: u, batch: 1, queue: make(chan []byte, 512)}
		keys[i], e = ecdh.X25519().GenerateKey(rand.Reader)
		check(t, e)
	}
	a, b := bs[0], bs[1]
	b.batch = max(1, batch)
	for i, v := range bs {
		v.remote = bs[1-i].u.LocalAddr().(*net.UDPAddr)
		go v.pump(ctx)
	}
	defer cancel()
	if batch == 0 {
		defer stacks[0].Close()
		defer stacks[1].Close()
		defer b.Close()
		bypass(t, stacks[0], stacks[1], a, b)
	} else {
		for i, v := range bs {
			d := device.NewDevice(stacks[i], v, device.NewLogger(device.LogLevelError, ""), 2)
			defer d.Close()
			check(t, d.IpcSet(fmt.Sprintf("private_key=%x\npublic_key=%x\nallowed_ip=%s/32\nendpoint=%s\n", keys[i].Bytes(), keys[1-i].PublicKey().Bytes(), ips[1-i].Addr(), v.remote)))
			check(t, d.Up())
		}
	}
	dst, e := stacks[1].ListenUDP(ctx, "udp4", ips[1])
	check(t, e)
	defer dst.Close()
	src, e := stacks[0].DialUDP(ctx, "udp4", ips[0], ips[1])
	check(t, e)
	defer src.Close()
	buf := make([]byte, 1500)
	check(t, dst.SetReadDeadline(time.Now().Add(4*time.Second)))
	_, e = src.Write(make([]byte, 64))
	check(t, e)
	_, _, e = dst.ReadFrom(buf)
	check(t, e)
	time.Sleep(50 * time.Millisecond)
	const count = 100000
	const size = 1250
	seen := make([]bool, count)
	delay := make([]int64, 0, count)
	tx, rx, calls, total := a.tx.Load(), b.rx.Load(), b.calls.Load(), b.total.Load()
	startCPU := cpu()
	start := time.Now()
	done := make(chan error, 1)
	go func() {
		p := make([]byte, size)
		for i := range count {
			time.Sleep(time.Until(start.Add(time.Duration(i) * 50 * time.Microsecond)))
			binary.BigEndian.PutUint64(p, uint64(i))
			binary.BigEndian.PutUint64(p[8:], uint64(time.Since(start)))
			if _, e := src.Write(p); e != nil {
				done <- e
				return
			}
		}
		done <- nil
	}()
	check(t, dst.SetReadDeadline(start.Add(5500*time.Millisecond)))
	var last time.Duration
	for len(delay) < count {
		n, _, e := dst.ReadFrom(buf)
		if os.IsTimeout(e) {
			break
		}
		check(t, e)
		if n != size {
			t.Fatal(n)
		}
		id := binary.BigEndian.Uint64(buf)
		if id >= count || seen[id] {
			continue
		}
		seen[id] = true
		last = time.Since(start)
		delay = append(delay, (last - time.Duration(binary.BigEndian.Uint64(buf[8:]))).Microseconds())
	}
	check(t, <-done)
	used := cpu() - startCPU
	if len(delay) == 0 {
		t.Fatal("no delivery")
	}
	slices.Sort(delay)
	sec := max(5.0, last.Seconds())
	fmt.Printf("ROW,%d,%d,%.3f,%d,%.2f,%d,%.3f,%d,%.3f,%.3f,%d,%d,%d\n", round, batch, float64(len(delay)*size*8)/sec/1e6, count-len(delay), used/sec*100, b.peak.Load(), float64(b.total.Load()-total)/float64(b.calls.Load()-calls), b.maxBatch.Load(), float64(delay[len(delay)/2])/1000, float64(delay[len(delay)*95/100])/1000, a.tx.Load()-tx, b.rx.Load()-rx, b.total.Load()-total)
}
func TestBatch(t *testing.T) {
	for round, order := range [][]int{{1, 8, 32, 64, 0}, {0, 64, 32, 8, 1}, {32, 0, 1, 64, 8}} {
		for _, n := range order {
			t.Run(fmt.Sprintf("r%d/b%d", round+1, n), func(t *testing.T) { run(t, round+1, n) })
		}
	}
}
