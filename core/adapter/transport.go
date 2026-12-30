package adapter

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/common/structure"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/internal/link"
	"github.com/metacubex/wireguard-go/conn"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

var XTunDiagnostics = func(link.Diagnostic) {}
var XTunQuality = func(string, link.Sample) {}
var XTunStatus = func(string, int64) {}
var errReturn = errors.New("udp return unavailable")
var errHandshake = errors.New("wireguard handshake timeout")
var errIdentity = errors.New("relay authentication failed")

type setupFailure string

func (f setupFailure) Error() string { return string(f) }

// Return only allow-listed stages and causes over the Android IPC channel.
// Mihomo may flatten wrapped errors to text including addresses and paths.
func stageFailure(stage string, e error) error {
	cause := "OTHER"
	if e == nil {
		cause = "PROTOCOL"
	} else {
		msg := strings.ToLower(e.Error())
		for _, match := range [][2]string{
			{"timeout", "TIMEOUT"}, {"deadline", "TIMEOUT"}, {"refused", "REFUSED"},
			{"reset", "RESET"}, {"eof", "EOF"}, {"closed", "EOF"}, {"unreachable", "ROUTE"},
			{"no route", "ROUTE"}, {"no such host", "DNS"}, {"certificate", "CERT"},
			{"reality", "REALITY"}, {"tls", "TLS"}, {"canceled", "CANCEL"},
		} {
			if strings.Contains(msg, match[0]) {
				cause = match[1]
				break
			}
		}
	}
	return setupFailure(stage + "_" + cause)
}
func XTunReason(e error) string {
	if f, ok := e.(setupFailure); ok {
		return string(f)
	}
	switch e {
	case errHandshake:
		return "WG"
	case errIdentity:
		return "AUTH"
	case errReturn:
		return "UDP"
	default:
		return "LINK"
	}
}

type splitProxy struct {
	xreturn *xhttpReturn
	arq     bool
	C.ProxyAdapter
	fec                link.Options
	opt                outbound.WireGuardOption
	upload, sni, token string
	pin                [32]byte
	pinned             bool
	port               int
	fallback           bool
	mu                 sync.Mutex
	wg                 *outbound.WireGuard
	bind               *returnBind
	closed, degraded   bool
}

func (l XTunLink) Build(p C.Proxy, nodes []map[string]any) (C.Proxy, error) {
	if l.Return >= 0 {
		return newSplitProxy(p, nodes[l.Upload], nodes[l.Download], nodes[l.Return])
	}
	return NewXTunProxy(p, nodes[l.Upload], nodes[l.Download])
}

func NewXTunProxy(p C.Proxy, node, wg map[string]any) (C.Proxy, error) {
	return newSplitProxy(p, node, wg, nil)
}

func newSplitProxy(p C.Proxy, node, wg, route map[string]any) (C.Proxy, error) {
	s := &splitProxy{ProxyAdapter: p.Adapter()}
	d := structure.NewDecoder(structure.Option{TagName: "proxy", WeaklyTypedInput: true, KeyReplacer: structure.DefaultKeyReplacer})
	if e := d.Decode(wg, &s.opt); e != nil {
		return nil, e
	}
	o := node["xtun-opts"].(map[string]any)
	fec, err := link.ParseOptions(o["fec"])
	if err != nil {
		return nil, err
	}
	source := node
	if _, explicit := o["return-proxy"]; explicit {
		if route == nil || route["name"] != o["return-proxy"] || o["transport"] != "xhttp" {
			return nil, errReturn
		}
		source = route
	}
	s.xreturn, err = parseXReturn(source, o)
	if err != nil {
		return nil, err
	}
	if route != nil {
		s.xreturn.option.Server, _ = route["server"].(string)
		s.xreturn.option.Port, _ = route["port"].(int)
	}
	s.fec = fec
	s.arq = true
	if enabled, ok := o["arq"].(bool); ok {
		s.arq = enabled
	}
	s.upload, _ = o["upload-server"].(string)
	if s.upload == "" {
		s.upload = s.opt.Server
	}
	if raw, ok := o["cert-sha256"]; ok {
		s.pin, s.pinned = parsePin(raw)
		if !s.pinned {
			return nil, errIdentity
		}
	}
	s.sni, _ = o["server-name"].(string)
	if s.pinned && s.sni == "" {
		s.sni = "xtund.invalid"
	}
	if s.sni == "" {
		s.sni = s.opt.Server
	}
	s.port, _ = o["relay-port"].(int)
	if s.port == 0 {
		s.port = 58800
	}
	s.token, _ = o["token"].(string)
	s.fallback, _ = o["fallback"].(bool)
	return NewProxy(s), nil
}
func (s *splitProxy) connect(ctx context.Context, ip netip.Addr) (*returnBind, error) {
	keep := false
	var u *net.UDPConn
	var e error
	if s.xreturn == nil {
		u, e = net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, uint16(s.port))))
		if e != nil {
			return nil, errReturn
		}

		defer func() {
			if !keep {
				u.Close()
			}
		}()
	}
	meta := &C.Metadata{NetWork: C.TCP}
	if e = meta.SetRemoteAddress(net.JoinHostPort(s.upload, strconv.Itoa(s.port))); e != nil {
		return nil, stageFailure("TARGET", e)
	}
	stream, e := s.ProxyAdapter.DialContext(ctx, meta)
	if e != nil {
		return nil, stageFailure("DIAL", e)
	}
	defer func() {
		if !keep {
			stream.Close()
		}
	}()
	c := tls.Client(stream, s.relayTLS())
	c.SetDeadline(time.Now().Add(10 * time.Second))
	if e = c.HandshakeContext(ctx); e != nil {
		var verify *tls.CertificateVerificationError
		if errors.Is(e, errIdentity) || errors.As(e, &verify) {
			return nil, errIdentity
		}
		return nil, stageFailure("TLS", e)
	}
	if e = link.Write(c, link.Hello, []byte(s.token)); e != nil {
		return nil, stageFailure("HELLO", e)
	}
	key, e := link.Key(c)
	if e != nil {
		return nil, stageFailure("TLS", e)
	}
	settings, _ := json.Marshal(map[string]any{"fec": s.fec, "arq": s.arq, "diagnostics": true})
	if s.xreturn != nil {
		settings, _ = json.Marshal(map[string]string{"transport": link.TCPMode})
	}
	if e = link.Write(c, link.Configure, settings); e != nil {
		return nil, stageFailure("HELLO", e)
	}
	k, id, e := link.Read(c)
	if e == nil && k == link.Denied {
		return nil, errIdentity
	}
	if e != nil || k != link.Session || len(id) != link.Size {
		return nil, stageFailure("SESSION", e)
	}
	if s.xreturn != nil {
		addr := net.JoinHostPort(ip.String(), strconv.Itoa(s.xreturn.option.Port))
		mode := "XHTTP4"
		if ip.Is6() {
			mode = "XHTTP6"
		}
		run, cancel := context.WithCancel(context.Background())
		b := &returnBind{Bind: conn.NewStdNetBind(), stream: c, mode: mode, remote: addr, cancel: cancel, queue: make(chan link.TimedPacket, 512), pongs: make(chan []byte, 4), done: make(chan struct{})}
		rx := link.TCPReceiver{Active: func(n int) { b.active.Store(int32(n)) }, Send: b.frame,
			Deliver: func(data []byte) {
				select {
				case b.queue <- link.TimedPacket{Data: data}:
				case <-b.done:
				}
			},
			Pong: func(data []byte) {
				select {
				case b.pongs <- data:
				default:
				}
			}}
		dial, closeRoute, err := s.xreturn.dialer(ip)
		if err != nil {
			b.shutdown()
			return nil, stageFailure("XHTTP", err)
		}
		rx.Dial = dial
		go func() { defer b.shutdown(); defer closeRoute(); rx.Run(run, key, id) }()
		stop := context.AfterFunc(ctx, cancel)
		k, _, e = link.Read(c)
		if !stop() || e != nil || k != link.Ready {
			b.shutdown()
			return nil, stageFailure("XHTTP", e)
		}
		c.SetDeadline(time.Time{})
		keep = true
		go func() { c.Read(make([]byte, 1)); b.shutdown() }()
		return b, nil
	}
	u.SetDeadline(time.Now().Add(2500 * time.Millisecond))
	if _, e = u.Write(append([]byte(link.Probe), id...)); e != nil {
		return nil, errReturn
	}
	data := make([]byte, 128)
	n, e := u.Read(data)
	if e != nil || n != 4+link.Size || string(data[:4]) != link.Proof {
		return nil, errReturn
	}
	if e = link.Write(c, link.Confirm, data[4:n]); e != nil {
		return nil, stageFailure("CONFIRM", e)
	}
	k, _, e = link.Read(c)
	if e != nil || k != link.Ready {
		return nil, stageFailure("READY", e)
	}
	c.SetDeadline(time.Time{})
	u.SetDeadline(time.Time{})
	keep = true
	b := &returnBind{rx: link.NewReceiver(key), fecMode: s.fec.Mode, Bind: conn.NewStdNetBind(), udp: u, stream: c, id: id, mode: "UDP4", queue: make(chan link.TimedPacket, 512), pongs: make(chan []byte, 4), done: make(chan struct{})}
	if s.arq {
		b.rx = link.NewARQReceiver(key, s.fec.Delay)
		b.rx.EnableOrdering()
	}
	b.rx.Meter = link.NewMeter()
	if ip.Is6() {
		b.mode = "UDP6"
	}
	go b.read()
	go func() { c.Read(make([]byte, 1)); b.shutdown() }()
	return b, nil
}
func (s *splitProxy) start(ctx context.Context, b *returnBind, ip netip.Addr) error {
	opt := s.opt
	opt.Server = ip.String()
	opt.Name = s.Name()
	opt.UDP = true
	if opt.MTU == 0 || opt.MTU > 1360 {
		opt.MTU = 1360
	}
	if opt.PersistentKeepalive == 0 {
		opt.PersistentKeepalive = 25
	}
	w, e := outbound.NewWireGuard(opt)
	if e != nil {
		b.shutdown()
		return stageFailure("WGSTART", e)
	}
	ok := false
	defer func() {
		if !ok {
			b.shutdown()
			w.Close()
		}
	}()
	if e = w.StartXTun(ctx, b); e != nil {
		return stageFailure("WGSTART", e)
	}
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	timeout := time.NewTimer(8 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-b.done:
			return setupFailure("STREAM")
		case <-timeout.C:
			return errHandshake
		case <-tick.C:
			if w.XTunReady() {
				s.wg = w
				s.bind = b
				ok = true
				XTunStatus(b.status(), -1)
				go b.monitor()
				go func() { <-b.done; s.recover(b) }()
				return nil
			}
		}
	}
}

// A retry belongs to exactly one failed session. A concurrent new dial may
// already have repaired it before the watchdog acquires the lock.
func (s *splitProxy) recover(old *returnBind) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.bind != old {
		return
	}
	if old != nil {
		XTunStatus("RETRY", -1)
		s.reset()
	}
	s.degraded = false
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	if _, e := s.open(ctx); e != nil {
		XTunStatus("ERROR_"+XTunReason(e), -1)
	}
}
func (s *splitProxy) reset() {
	if s.bind != nil {
		s.bind.shutdown()
		s.wg.Close()
		s.bind = nil
		s.wg = nil
	}
}
func (s *splitProxy) open(ctx context.Context) (C.ProxyAdapter, error) {
	host := s.opt.Server
	if s.xreturn != nil && s.xreturn.option.Server != "" {
		host = s.xreturn.option.Server
	}
	resolved := false
	for index, resolve := range []func(context.Context, string) (netip.Addr, error){resolver.ResolveIPv6, resolver.ResolveIPv4} {
		lookup, cancel := context.WithTimeout(ctx, 3*time.Second)
		ip, e := netip.ParseAddr(host)
		if e != nil {
			ip, e = resolve(lookup, host)
		} else if ip.Unmap().Is4() != (index == 1) {
			cancel()
			continue
		}
		cancel()
		if e != nil {
			continue
		}
		resolved = true
		b, e := s.connect(ctx, ip)
		if e == errReturn {
			continue
		}
		if e != nil {
			return nil, e
		}
		if e = s.start(ctx, b, ip); e != nil {
			return nil, e
		}
		return s.wg, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !resolved {
		return nil, setupFailure("RESOLVE")
	}
	if s.fallback {
		s.degraded = true
		XTunStatus("FALLBACK", -1)
		time.AfterFunc(30*time.Second, func() { s.recover(nil) })
		return s.ProxyAdapter, nil
	}
	return nil, errReturn
}
func (s *splitProxy) choose(ctx context.Context) (C.ProxyAdapter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, net.ErrClosed
	}
	if s.degraded {
		return s.ProxyAdapter, nil
	}
	if s.bind != nil {
		select {
		case <-s.bind.done:
			s.reset()
		default:
			return s.wg, nil
		}
	}
	return s.open(ctx)
}
func (s *splitProxy) Warm(ctx context.Context) error { _, e := s.choose(ctx); return e }
func (s *splitProxy) SupportUDP() bool               { return true }
func (s *splitProxy) IsL3Protocol(*C.Metadata) bool  { return true }
func (s *splitProxy) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	p, e := s.choose(ctx)
	if e != nil {
		return nil, e
	}
	return p.DialContext(ctx, m)
}
func (s *splitProxy) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	p, e := s.choose(ctx)
	if e != nil {
		return nil, e
	}
	if !p.SupportUDP() {
		return nil, errors.New("fallback lacks UDP")
	}
	return p.ListenPacketContext(ctx, m)
}
func (s *splitProxy) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.reset()
	return s.ProxyAdapter.Close()
}
