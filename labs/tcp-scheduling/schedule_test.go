package loop

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"

	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net"
	"net/netip"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func field(t *testing.T, d *device.Device, name string) string {
	s, e := d.IpcGet()
	check(t, e)
	for _, l := range strings.Split(s, "\n") {
		if v, ok := strings.CutPrefix(l, name+"="); ok {
			return v
		}
	}
	t.Fatal("missing " + name)
	return ""
}

// Mobile side never opens an outer UDP socket. Only C talks to its WG peer over loopback UDP.
type split struct {
	conn.Bind
	up net.Conn
	mu sync.Mutex

	stop  chan struct{}
	inbox chan []byte
}

func (b *split) BatchSize() int { return 1 }
func (b *split) Open(_ uint16) ([]conn.ReceiveFunc, uint16, error) {
	stop := make(chan struct{})
	b.stop = stop
	ep, e := b.ParseEndpoint("[::1]:58800")
	if e != nil {
		return nil, 0, e
	}
	return []conn.ReceiveFunc{func(pkts [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		var p []byte
		select {
		case <-stop:
			return 0, net.ErrClosed
		case p = <-b.inbox:
			if p == nil {
				return 0, net.ErrClosed
			}
		}
		if len(p) > len(pkts[0]) {
			return 0, io.ErrShortBuffer
		}
		sizes[0] = copy(pkts[0], p)
		eps[0] = ep

		return 1, nil
	}}, 58800, nil
}
func (b *split) Close() error {
	if b.stop != nil {
		close(b.stop)
		b.stop = nil
	}
	return nil
}
func (b *split) Send(ps [][]byte, _ conn.Endpoint) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, p := range ps {
		if e := put(b.up, p); e != nil {
			return e
		}
	}
	return nil
}
func get(c net.Conn) ([]byte, error) {
	var l uint16
	if err := binary.Read(c, binary.BigEndian, &l); err != nil {
		return nil, err
	}
	if l < 32 || l > 2048 {
		return nil, fmt.Errorf("frame length %d", l)
	}
	buf := make([]byte, l)
	_, err := io.ReadFull(c, buf)
	return buf, err
}
func put(c net.Conn, p []byte) error {
	_, err := io.Copy(c, bytes.NewReader(append(binary.BigEndian.AppendUint16(nil, uint16(len(p))), p...)))
	return err
}

func streams(t *testing.T) (net.Conn, [2]net.Conn, net.Conn, [2]net.Conn) {
	pair, e := tls.LoadX509KeyPair(os.Getenv("CERT"), os.Getenv("KEY"))
	check(t, e)
	roots := x509.NewCertPool()
	leaf, e := x509.ParseCertificate(pair.Certificate[0])
	check(t, e)
	roots.AddCert(leaf)
	cli := &tls.Config{RootCAs: roots, ServerName: "relay.test", MinVersion: tls.VersionTLS13}
	srv := &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13}
	listen := func(network, addr string) net.Listener {
		l, e := net.Listen(network, addr)
		check(t, e)
		t.Cleanup(func() { l.Close() })
		return l
	}
	a := listen("tcp4", "127.0.0.1:19105")
	b := listen("tcp6", "[::1]:0")
	c := listen("tcp6", "[::1]:0")
	// B models plain TCP accept+connect. No TLS termination on B.
	for i := 0; i < 2; i++ {
		go func() {
			x, err := b.Accept()
			if err != nil {
				return
			}
			defer x.Close()
			y, err := net.Dial("tcp6", c.Addr().String())
			if err != nil {
				return
			}
			defer y.Close()

			go func() { io.Copy(y, x); y.Close() }()
			io.Copy(x, y)
		}()
	}
	connect := func(l net.Listener, network, addr string) (*tls.Conn, *tls.Conn) {
		ready := make(chan *tls.Conn, 1)
		go func() {
			raw, err := l.Accept()
			if err != nil {
				return
			}
			conn := tls.Server(raw, srv)
			conn.SetDeadline(time.Now().Add(85 * time.Second))
			if conn.Handshake() != nil {
				conn.Close()
				return
			}
			ready <- conn
		}()
		raw, e := net.DialTimeout(network, addr, 3*time.Second)
		check(t, e)
		x := tls.Client(raw, cli)
		x.SetDeadline(time.Now().Add(85 * time.Second))
		t.Cleanup(func() { x.Close() })
		check(t, x.Handshake())
		select {
		case y := <-ready:
			t.Cleanup(func() { y.Close() })
			return x, y
		case <-time.After(2 * time.Second):
			t.Fatal("no server TLS session")
		}
		return nil, nil
	}
	up, cu := connect(a, "tcp4", "127.0.0.1:19110")
	var downs, cds [2]net.Conn
	for i := 0; i < 2; i++ {
		down, cd := connect(c, "tcp6", b.Addr().String())
		// Bind the two TLS sessions, using an exporter from each.
		proof := func(u, d *tls.Conn) []byte {
			us, ds := u.ConnectionState(), d.ConnectionState()
			key, e := us.ExportKeyingMaterial("EXPORTER-uplink-lab", nil, 32)
			check(t, e)
			binding, e := ds.ExportKeyingMaterial("EXPORTER-return-lab", nil, 32)
			check(t, e)
			h := hmac.New(sha256.New, key)
			h.Write(binding)
			return h.Sum(nil)
		}
		check(t, put(down, proof(up, down)))
		v, e := get(cd)
		check(t, e)
		if !hmac.Equal(v, proof(cu, cd)) {
			t.Fatal("mismatched sessions")
		}
		downs[i], cds[i] = down, cd
	}
	return up, downs, cu, cds
}
func TestSchedule(t *testing.T) {
	up, down, cUp, cDown := streams(t)
	binds := &split{Bind: conn.NewDefaultBind(), up: up, inbox: make(chan []byte, 4096)}
	var d [2]*device.Device
	var n [2]*netstack.Net
	var k [2]*ecdh.PrivateKey
	ips := [2][]netip.Addr{{netip.MustParseAddr("10.66.66.1"), netip.MustParseAddr("fd42::1")}, {netip.MustParseAddr("10.66.66.2"), netip.MustParseAddr("fd42::2")}}
	for i := range d {
		key, e := ecdh.X25519().GenerateKey(rand.Reader)
		check(t, e)
		k[i] = key
		tun, stack, e := netstack.CreateNetTUN(ips[i], nil, 1360)
		check(t, e)
		n[i] = stack
		var bind conn.Bind = conn.NewDefaultBind()
		if i == 1 {
			bind = binds
		}
		d[i] = device.NewDevice(tun, bind, device.NewLogger(device.LogLevelError, ""))
		defer d[i].Close()
	}
	for i := range d {
		j := 1 - i
		cfg := fmt.Sprintf("private_key=%x\nlisten_port=0\npublic_key=%x\nallowed_ip=%s/32\nallowed_ip=%s/128\n", k[i].Bytes(), k[j].PublicKey().Bytes(), ips[j][0], ips[j][1])
		if i == 1 {
			cfg += "endpoint=[::1]:58800\n"
		}
		check(t, d[i].IpcSet(cfg))
		check(t, d[i].Up())
	}
	sink := netip.MustParseAddrPort("127.0.0.1:" + field(t, d[0], "listen_port"))
	relay, e := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(sink))
	check(t, e)
	defer relay.Close()
	// The only return scheduling input is an authenticated application receipt
	// (per-stream highest complete frame number). No TCP_INFO or TCP ACK access.
	start := time.Now()
	stop := make(chan struct{})
	defer close(stop)
	var scene, policy, epoch, extra, issued atomic.Int64
	var delivered, confirmed [2]atomic.Uint64
	var seen sync.Map
	var serial atomic.Uint64
	type message struct {
		p   []byte
		due time.Time
	}
	pipe := func(read func() ([]byte, error), delay func() time.Duration, handle func([]byte)) {
		q := make(chan message, 4096)
		go func() {
			defer close(q)
			for {
				p, err := read()
				if err != nil {
					return
				}
				select {
				case q <- message{p, time.Now().Add(delay())}:
				case <-stop:
					return
				}
			}
		}()
		go func() {
			for m := range q {
				if wait := time.Until(m.due); wait > 0 {
					time.Sleep(wait)
				}
				select {
				case <-stop:
					return
				default:
					handle(m.p)
				}
			}
		}()
	}
	// Both directions have a 20 ms delivery floor. At the receiving end a
	// stalled stream releases queued records in order after the pause.
	for i := range down {
		i := i
		pipe(func() ([]byte, error) { return get(down[i]) }, func() time.Duration {
			ms := (time.Since(start).Milliseconds() - epoch.Load()) % 500
			test := scene.Load()
			if test != 0 && (test == 2 || i == 0) && ms >= 180 && ms < 300 {
				return time.Duration(20+300-ms) * time.Millisecond
			}
			return 20 * time.Millisecond
		}, func(p []byte) {
			seq := binary.BigEndian.Uint64(p[:8])
			delivered[i].Store(binary.BigEndian.Uint64(p[8:16]))
			if seq == 0 {
				return
			}
			if _, exists := seen.LoadOrStore(seq, true); !exists {
				binds.inbox <- p[16:]
			}
		})
	}
	pipe(func() ([]byte, error) { return get(cUp) }, func() time.Duration { return 20 * time.Millisecond }, func(p []byte) {
		if p[0] == 0xfa {
			for i := range confirmed {
				confirmed[i].Store(binary.BigEndian.Uint64(p[1+8*i:]))
			}
		} else {
			relay.Write(p)
		}
	})
	go func() {
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		var last [2]uint64
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				progress := [2]uint64{delivered[0].Load(), delivered[1].Load()}
				if progress == last {
					continue
				}
				last = progress
				frame := make([]byte, 32)
				frame[0] = 0xfa
				for i, n := range progress {
					binary.BigEndian.PutUint64(frame[1+i*8:], n)
				}
				binds.mu.Lock()
				err := put(up, frame)
				binds.mu.Unlock()
				if err != nil {
					return
				}
			}
		}
	}()
	raw := make(chan []byte, 4096)
	go func() {
		for {
			buf := make([]byte, 2048)
			n, e := relay.Read(buf)
			if e != nil {
				return
			}
			raw <- buf[:n]
		}
	}()
	go func() {
		type flight struct {
			seq, local uint64
			at         time.Time
			payload    []byte
			copied     bool
		}
		var pending [2][]flight
		var counter [2]uint64
		send := func(lane int, seq uint64, p []byte) {
			counter[lane]++
			frame := binary.BigEndian.AppendUint64(nil, seq)
			frame = binary.BigEndian.AppendUint64(frame, counter[lane])
			if put(cDown[lane], append(frame, p...)) != nil {
				return
			}
		}
		tick := time.NewTicker(2 * time.Millisecond)
		defer tick.Stop()
		var blocked [2]bool
		var progress [2]time.Time
		var reserveUntil, lastProbe time.Time
		for {
			select {
			case <-stop:
				return
			case p := <-raw:
				seq := serial.Add(1)
				lane := int(seq % 2)
				pol := policy.Load()
				if pol == 3 {
					lane = 0
					if time.Now().Before(reserveUntil) {
						lane = 1
					}
				}
				if pol == 0 {
					lane = 0
				}
				if pol == 2 && blocked[lane] && !blocked[1-lane] {
					lane = 1 - lane
				}
				send(lane, seq, p)
				issued.Add(1)
				pending[lane] = append(pending[lane], flight{seq, counter[lane], time.Now(), p, false})
			case now := <-tick.C:
				for i, q := range pending {
					ack := confirmed[i].Load()
					for len(q) > 0 && q[0].local <= ack {
						progress[i] = q[0].at
						q = q[1:]
					}
					pending[i] = q
					blocked[i] = len(q) > 0 && now.Sub(q[0].at) >= 65*time.Millisecond
				}
				if policy.Load() == 3 {
					// No plaintext or TCP metadata: compare progress on a standby marker.
					if now.Sub(lastProbe) >= 10*time.Millisecond {
						lastProbe = now
						send(1, 0, make([]byte, 16))
						pending[1] = append(pending[1], flight{local: counter[1], at: now, copied: true})
					}
					if blocked[0] && !blocked[1] && now.After(reserveUntil) && progress[1].Sub(pending[0][0].at) >= 10*time.Millisecond {
						// Copy a bounded prefix before sending new frames on the spare.
						if len(pending[0]) <= 96 {
							for j := range pending[0] {
								f := &pending[0][j]
								if !f.copied && now.Sub(f.at) <= 150*time.Millisecond {
									send(1, f.seq, f.payload)
									f.copied = true
									extra.Add(1)
								}
							}
							reserveUntil = now.Add(180 * time.Millisecond)
						}
					}
					continue
				}
				if policy.Load() != 2 {
					continue
				}
				for i, q := range pending {
					if !blocked[i] || blocked[1-i] {
						continue
					}
					// Require independent evidence of progress. Never duplicate a duplicate.
					if progress[1-i].Sub(q[0].at) < 10*time.Millisecond {
						continue
					}
					budget := 4
					for j := range q {
						if q[j].copied || now.Sub(q[j].at) < 65*time.Millisecond {
							continue
						}
						if now.Sub(q[j].at) > 150*time.Millisecond {
							continue
						}
						send(1-i, q[j].seq, q[j].payload)
						q[j].copied = true
						extra.Add(1)
						budget--
						if budget == 0 {
							break
						}
					}
				}
			}
		}
	}()
	addr := netip.AddrPortFrom(ips[0][0], 9000)
	srv, e := n[0].ListenUDPAddrPort(addr)
	check(t, e)
	defer srv.Close()
	cli, e := n[1].DialUDPAddrPort(netip.AddrPortFrom(ips[1][0], 0), addr)
	check(t, e)
	defer cli.Close()
	warm := make([]byte, 1200)
	_, e = cli.Write(warm)
	check(t, e)
	check(t, srv.SetDeadline(time.Now().Add(5*time.Second)))
	_, peer, e := srv.ReadFrom(warm)
	check(t, e)
	_, e = srv.WriteTo(warm, peer)
	check(t, e)
	check(t, cli.SetDeadline(time.Now().Add(5*time.Second)))
	_, e = cli.Read(warm)
	check(t, e)
	time.Sleep(200 * time.Millisecond)
	const N = 2000
	for cond := 0; cond < 3; cond++ {
		policies := []int{0, 1, 2, 3}
		if os.Getenv("EXPERIMENT") == "base" {
			policies = policies[:3]
		}
		if os.Getenv("EXPERIMENT") == "standby" {
			policies = policies[3:]
		}
		for trial := range policies {
			pol := policies[(trial+cond)%len(policies)]
			policy.Store(int64(pol))
			epoch.Store(time.Since(start).Milliseconds())
			scene.Store(int64(cond))
			extra.Store(0)
			issued.Store(0)
			check(t, srv.SetDeadline(time.Now().Add(4*time.Second)))
			check(t, cli.SetDeadline(time.Now().Add(4*time.Second)))
			sent := time.Now()
			go func() {
				for j := 0; j < N; j++ {
					time.Sleep(time.Until(sent.Add(time.Duration(j) * time.Millisecond)))
					p := make([]byte, 1200)
					binary.BigEndian.PutUint64(p, uint64(j))
					binary.BigEndian.PutUint64(p[8:], uint64(time.Since(sent)))
					if _, err := srv.WriteTo(p, peer); err != nil {
						return
					}
				}
			}()
			lat := make([]int, 0, N)
			seenID := make([]bool, N)
			buf := make([]byte, 1500)
			high, depth, late := -1, 0, 0
			for j := 0; j < N; j++ {
				size, e := cli.Read(buf)
				check(t, e)
				id := int(binary.BigEndian.Uint64(buf))
				if size != 1200 || id < 0 || id >= N || seenID[id] {
					t.Fatal("bad frame", id)
				}
				seenID[id] = true
				if high > id {
					late++
					if high-id > depth {
						depth = high - id
					}
				} else {
					high = id
				}
				delay := time.Since(sent) - time.Duration(binary.BigEndian.Uint64(buf[8:]))
				lat = append(lat, int(delay.Microseconds()))
			}
			time.Sleep(230 * time.Millisecond)
			sort.Ints(lat)
			t.Logf("scene=%d policy=%d delivered=%d p50_us=%d p95_us=%d p99_us=%d late=%d depth=%d extra=%d issued=%d", cond, pol, len(lat), lat[999], lat[1899], lat[1979], late, depth, extra.Load(), issued.Load())
		}
	}
}
