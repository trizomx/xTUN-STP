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
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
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

type observed struct {
	tun.Device
	acks atomic.Int64
}

// Count pure TCP ACKs after server decryption. This lab generates IPv4 without options.
func (o *observed) Write(bufs [][]byte, off int) (int, error) {
	for _, buf := range bufs {
		p := buf[off:]
		if len(p) >= 40 && p[0] == 0x45 && p[9] == 6 && p[33] == 16 && len(p) == 20+int(p[32]>>4)*4 {
			o.acks.Add(1)
		}
	}
	return o.Device.Write(bufs, off)
}

// Mobile side never opens an outer UDP socket. Only C talks to its WG peer over loopback UDP.
type split struct {
	conn.Bind
	up, down net.Conn
	mu       sync.Mutex
	once     sync.Once
	stop     chan struct{}
	inbox    chan []byte
	in       atomic.Int64
}

func (b *split) BatchSize() int { return 1 }
func (b *split) Open(_ uint16) ([]conn.ReceiveFunc, uint16, error) {
	stop := make(chan struct{})
	b.stop = stop
	b.once.Do(func() {
		b.inbox = make(chan []byte, 256)
		go func() {
			defer close(b.inbox)
			for {
				p, err := get(b.down)
				if err != nil {
					return
				}
				b.inbox <- p
			}
		}()
	})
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
		b.in.Add(1)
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

type meter struct {
	w     io.Writer
	count atomic.Int64
}

func (m *meter) Write(p []byte) (int, error) {
	n, e := m.w.Write(p)
	m.count.Add(int64(n))
	return n, e
}
func streams(t *testing.T, sent, received *meter) (net.Conn, net.Conn, net.Conn, net.Conn) {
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
		sent.w = y
		received.w = x
		go func() { io.Copy(sent, x); y.Close() }()
		io.Copy(received, y)
	}()
	connect := func(l net.Listener, network, addr string) (*tls.Conn, *tls.Conn) {
		ready := make(chan *tls.Conn, 1)
		go func() {
			raw, err := l.Accept()
			if err != nil {
				return
			}
			conn := tls.Server(raw, srv)
			conn.SetDeadline(time.Now().Add(25 * time.Second))
			if conn.Handshake() != nil {
				conn.Close()
				return
			}
			ready <- conn
		}()
		raw, e := net.DialTimeout(network, addr, 3*time.Second)
		check(t, e)
		x := tls.Client(raw, cli)
		x.SetDeadline(time.Now().Add(25 * time.Second))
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
	return up, down, cu, cd
}
func TestFixedTCP(t *testing.T) {
	var sent, received meter
	up, down, cUp, cDown := streams(t, &sent, &received)
	binds := &split{Bind: conn.NewDefaultBind(), up: up, down: down}
	var server *observed
	data := make([]byte, 1<<20)
	_, err := rand.Read(data)
	check(t, err)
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
		if i == 0 {
			server = &observed{Device: tun}
			tun = server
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
	var ups, downs atomic.Int64
	go func() {
		for {
			p, err := get(cUp)
			if err != nil {
				return
			}
			if _, err = relay.Write(p); err != nil {
				return
			}
			ups.Add(1)
		}
	}()
	go func() {
		b := make([]byte, 65535)
		for {
			n, err := relay.Read(b)
			if err != nil {
				return
			}
			if put(cDown, b[:n]) != nil {
				return
			}
			downs.Add(1)
		}
	}()
	addr := netip.AddrPortFrom(ips[0][0], 9000)
	ln, e := n[0].ListenTCPAddrPort(addr)
	check(t, e)
	web := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) })}
	defer web.Close()
	go web.Serve(ln)
	c := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: n[1].DialContext, DisableKeepAlives: true}}
	for trial := 1; trial <= 3; trial++ {
		r, e := c.Get("http://" + addr.String() + "/")
		check(t, e)
		b, e := io.ReadAll(r.Body)
		r.Body.Close()
		check(t, e)
		if r.StatusCode != 200 || !bytes.Equal(b, data) {
			t.Fatal("HTTP mismatch")
		}

	}
	srv, e := n[0].ListenUDPAddrPort(addr)
	check(t, e)
	defer srv.Close()
	cli, e := n[1].DialUDPAddrPort(netip.AddrPortFrom(ips[1][0], 0), addr)
	check(t, e)
	defer cli.Close()
	deadline := time.Now().Add(6 * time.Second)
	check(t, srv.SetDeadline(deadline))
	check(t, cli.SetDeadline(deadline))
	buf := make([]byte, 1500)
	for i := 0; i < 100; i++ {
		p := make([]byte, 1200)
		_, e = rand.Read(p)
		check(t, e)
		_, e = cli.Write(p)
		check(t, e)
		m, from, e := srv.ReadFrom(buf)
		check(t, e)
		if !bytes.Equal(buf[:m], p) {
			t.Fatal("uplink mismatch")
		}
		_, e = srv.WriteTo(buf[:m], from)
		check(t, e)
		m, e = cli.Read(buf)
		check(t, e)
		if !bytes.Equal(buf[:m], p) {
			t.Fatal("downlink mismatch")
		}
	}
	time.Sleep(100 * time.Millisecond)
	t.Logf("IPv6 B stream bytes up=%d down=%d", sent.count.Load(), received.count.Load())
	if received.count.Load() < 3<<20 || sent.count.Load() > 65536 {
		t.Fatal("IPv6 traffic mismatch")
	}
	t.Logf("validated 3 x 1 MiB HTTP 200 and 100 x 1200 byte UDP echoes; pure inner TCP ACKs=%d; WG frames up=%d down=%d", server.acks.Load(), ups.Load(), downs.Load())
	if server.acks.Load() < 2 || ups.Load() < 100 || downs.Load() < 2000 || binds.in.Load() != downs.Load() {
		t.Fatal("unexpected path counts")
	}
}
