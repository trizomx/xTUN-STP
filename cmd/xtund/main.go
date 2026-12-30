// xtund relays encrypted WireGuard datagrams. Optional embedded WG terminates UDP and XHTTP sessions.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/trizomx/xtun/internal/link"
	"log"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"
)

type binding struct {
	addr      *net.UDPAddr
	challenge []byte
}

var pending sync.Map
var udp *net.UDPConn
var backend *net.UDPAddr
var token []byte

func random() []byte {
	b := make([]byte, link.Size)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return b
}
func probes() {
	buf := make([]byte, 128)
	for {
		n, from, e := udp.ReadFromUDP(buf)
		if e != nil {
			return
		}
		if n != 4+link.Size || string(buf[:4]) != link.Probe {
			continue
		}
		if slot, ok := pending.Load(string(buf[4:n])); ok {
			q := slot.(chan binding)
			select {
			case q <- binding{from, random()}:
			default:
			}
		}
	}
}
func serve(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(12 * time.Second))
	k, b, e := link.Read(c)
	if e != nil || k != link.Hello || subtle.ConstantTimeCompare(token, b) != 1 {
		link.Write(c, link.Denied, nil)
		return
	}
	key, err := link.Key(c.(*tls.Conn))
	if err != nil {
		return
	}
	k, b, e = link.Read(c)
	var fields map[string]any
	if e != nil || k != link.Configure || len(b) > 512 || json.Unmarshal(b, &fields) != nil {
		return
	}
	if mode, found := fields["transport"]; found {
		if mode == link.TCPMode {
			serveTCP(c, key)
		} else {
			link.Write(c, link.Denied, nil)
		}
		return
	}
	arq, ok := fields["arq"].(bool)
	if !ok {
		return
	}
	opts, err := link.ParseOptions(fields["fec"])
	if err != nil {
		return
	}
	id := random()
	q := make(chan binding, 1)
	pending.Store(string(id), q)
	defer pending.Delete(string(id))
	if link.Write(c, link.Session, id) != nil {
		return
	}
	var dst *net.UDPAddr
	timer := time.NewTimer(7 * time.Second)
	defer timer.Stop()
	select {
	case probe := <-q:
		if _, e = udp.WriteToUDP(append([]byte(link.Proof), probe.challenge...), probe.addr); e != nil {
			return
		}
		k, b, e = link.Read(c)
		if e != nil || k != link.Confirm || !bytes.Equal(probe.challenge, b) {
			return
		}
		dst = probe.addr
	case <-timer.C:
		return
	}
	pending.Delete(string(id))
	wg, e := openBackend()
	if e != nil {
		return
	}
	defer wg.Close()
	if link.Write(c, link.Ready, nil) != nil {
		return
	}
	var meter *link.Meter
	depth := func() int { return 0 }
	if fields["diagnostics"] == true {
		if q, ok := wg.(interface {
			queueMeter() (*link.Meter, func() int)
		}); ok {
			meter, depth = q.queueMeter()
		} else {
			meter = link.NewMeter()
		}
	}
	feedback := make(chan link.Sample, 1)
	send := func(data []byte) error {
		_, err := udp.WriteToUDP(data, dst)
		meter.Frame(data, err != nil)
		if err != nil && meter != nil {
			log.Print("diagnostics: UDP data send failed")
		}
		return err
	}
	var cache *link.Cache
	if arq {
		cache = link.NewCache(key, send)
		send = cache.Send
	}
	go func() {
		defer c.Close()
		enc := link.NewEncoder(opts, key, send)
		data := make([]byte, link.Max)
		var deadline, tail time.Time
		for {
			select {
			case sample := <-feedback:
				if enc.Adapt(sample) != nil {
					return
				}
			default:
			}
			d := enc.Deadline()
			if !tail.IsZero() && (d.IsZero() || tail.Before(d)) {
				d = tail
			}
			if !d.Equal(deadline) {
				if wg.SetReadDeadline(d) != nil {
					return
				}
				deadline = d
			}
			n, err := wg.Read(data)
			if err != nil {
				if os.IsTimeout(err) && !deadline.IsZero() {
					now := time.Now()
					if due := enc.Deadline(); !due.IsZero() && !now.Before(due) && enc.Flush() != nil {
						return
					}
					if !tail.IsZero() && !now.Before(tail) {
						if cache.Tail() != nil {
							return
						}
						tail = time.Time{}
					}
					continue
				}
				return
			}
			now := time.Now()
			if arq {
				tail = now.Add(link.TailDelay)
			}
			meter.WGBytes(n)
			if enc.Push(data[:n], now) != nil {
				return
			}
		}
	}()
	for {
		c.SetReadDeadline(time.Now().Add(50 * time.Second))
		kind, data, e := link.Read(c)
		if e != nil {
			return
		}
		switch kind {
		case link.Payload:
			if len(data) < 32 || data[0] < 1 || data[0] > 4 {
				return
			}
			if _, e = wg.Write(data); e != nil {
				return
			}
		case link.Nack:
			if cache == nil || cache.Resend(data, time.Now()) != nil {
				return
			}
		case link.Feedback:
			var sample link.Sample
			if len(data) > 512 || json.Unmarshal(data, &sample) != nil {
				return
			}
			select {
			case feedback <- sample:
			default:
			}
		case link.Ping:
			if len(data) != 16 {
				return
			}
			pong := append([]byte(link.Pong), data...)
			if meter != nil {
				pong = link.DiagnosticPong(key, data, meter.Snapshot(depth()))
			}
			if _, e = udp.WriteToUDP(pong, dst); e != nil {
				return
			}
		default:
			return
		}
	}
}
func main() {
	addr := flag.String("listen", "127.0.0.1:58800", "TLS uplink address")
	down := flag.String("udp", ":58800", "UDP return address")
	pending := flag.Int("tcp-pending", tcpPending, "XHTTP6 max unacknowledged frames per lane")
	age := flag.Int("tcp-age", tcpAgeMs, "XHTTP6 stop assigning a lane after oldest unacked frame age in ms")
	wg := flag.String("wg", "127.0.0.1:51820", "local WireGuard peer")
	path := flag.String("identity", "/etc/xtun/identity.pem", "persistent self-signed TLS identity")
	printPin := flag.Bool("print-pin", false, "initialize if missing, print certificate SHA-256 and exit")
	secret := flag.String("token-file", "", "shared admission token (mandatory outside loopback)")
	max := flag.Int("max", 128, "session limit")

	config := flag.String("embedded-config", "", "UDP and XHTTP: single peer WG credentials")
	check := flag.Bool("check-embedded", false, "check embedded WG configuration and exit")
	initSS := flag.Bool("ss-init", false, "generate SS port and password on stdout and exit")
	ssPath := flag.String("ss-config", os.Getenv("XTUN_SS_CONFIG"), "SS inbound credential file")
	flag.Parse()
	if *initSS {
		v, e := newSSConfig()
		if e != nil {
			log.Fatal(e)
		}
		fmt.Println(v)
		return
	}
	if *pending < 1 || *pending > 512 || *age < 1 || *age > 1000 {
		log.Fatal("tcp-pending must be 1..512 and tcp-age 1..1000 ms")
	}
	tcpPending, tcpAgeMs = *pending, *age
	if *config != "" || *check {
		if err := loadEmbedded(*config); err != nil {
			log.Fatal(err)
		}
		if *check {
			w, err := startEmbedded()
			if err != nil {
				log.Fatal(err)
			}
			w.Close()
			return
		}
		log.Printf("xtund XHTTP6-T1 UDP + XHTTP embedded WG (IPv4 direct), inner TCP BBR, pending=%d age=%dms", tcpPending, tcpAgeMs)
	}
	pair, e := identity(*path)
	if e != nil {
		log.Fatal(e)
	}
	pin := sha256.Sum256(pair.Certificate[0])
	if *printPin {
		fmt.Printf("%x\n", pin)
		return
	}
	log.Printf("cert-sha256: %x", pin)
	if *max < 1 || *max > 4096 {
		log.Fatal("invalid session limit")
	}
	host, _, e := net.SplitHostPort(*addr)
	if e != nil {
		log.Fatal(e)
	}
	if *secret != "" {
		data, e := os.ReadFile(*secret)
		if e != nil {
			log.Fatal(e)
		}
		token = []byte(strings.TrimSpace(string(data)))
		if len(token) < 32 || len(token) > 256 {
			log.Fatal("token must be 32-256 bytes")
		}
	} else if !net.ParseIP(host).IsLoopback() {
		log.Fatal("public TCP listener requires -token-file")
	}
	backend, e = net.ResolveUDPAddr("udp", *wg)
	if e != nil || !backend.IP.IsLoopback() {
		log.Fatal("backend must use loopback")
	}
	d, e := net.ResolveUDPAddr("udp", *down)
	if e != nil {
		log.Fatal(e)
	}
	udp, e = net.ListenUDP("udp", d)
	if e != nil {
		log.Fatal(e)
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}}
	l, e := tls.Listen("tcp", *addr, cfg)
	if e != nil {
		log.Fatal(e)
	}
	// Raw return frames are only accepted from the local Xray instance.
	_, port, _ := net.SplitHostPort(*addr)
	r, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.2", port))
	if err != nil {
		log.Fatal(err)
	}
	go acceptLanes(r, *max*link.Lanes)
	go probes()
	slots := make(chan struct{}, *max)
	if *ssPath != "" {
		target, err := netip.ParseAddrPort(*addr)
		if err != nil {
			log.Fatal(err)
		}
		if err = startSS(*ssPath, target, cfg, slots); err != nil {
			log.Fatal(err)
		}
	}
	for {
		c, e := l.Accept()
		if e != nil {
			log.Fatal(e)
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); serve(c) }()
		default:
			c.Close()
		}
	}
}
