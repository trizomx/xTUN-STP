package main

import (
	"context"
	"encoding/binary"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net"
	"net/netip"
	"sync/atomic"
	"time"
)

const ms = time.Millisecond
const lanes = 6

var be = binary.BigEndian
var injected atomic.Int64
var origin atomic.Pointer[time.Time]

func must(err error) {
	if err != nil {
		panic(err)
	}
}

type host struct {
	dev   tun.Device
	stack *netstack.Net
	addr  netip.Addr
}

func endpoint(ip string, mtu int) host {
	a := netip.MustParseAddr(ip)
	t, n, e := netstack.CreateNetTUN([]netip.Addr{a}, nil, mtu)
	must(e)
	return host{t, n, a}
}

type packet struct {
	at time.Time
	b  []byte
}

func grab(t tun.Device) []byte {
	buf := make([]byte, 1600)
	var lengths [1]int
	_, e := t.Read([][]byte{buf}, lengths[:], 0)
	must(e)
	if lengths[0] == 1600 {
		panic("oversize")
	}
	return buf[:lengths[0]]
}
func inject(t tun.Device, b []byte) { _, e := t.Write([][]byte{b}, 0); must(e) }

// Shared link for all six flows. Delay transport ACKs inside the stack path.
func path(src, dst host, delay time.Duration, down, loss bool) {
	q := make(chan packet, 16000)
	go func() {
		for p := range q {
			time.Sleep(time.Until(p.at))
			inject(dst.dev, p.b)
		}
	}()
	var next time.Time
	for {
		b := grab(src.dev)
		now := time.Now()
		if next.Before(now) {
			next = now
		}
		if down {
			if t := origin.Load(); blackhole && t != nil && be.Uint16(b[40:]) == 9000 && now.Sub(*t) >= 5*time.Second && now.Sub(*t) < 6600*ms {
				silenced.Add(1)
				continue
			}
			next = next.Add(time.Duration(40 * len(b)))
			if t := origin.Load(); loss && t != nil && len(b) > 500 && be.Uint16(b[40:]) == 9000 {
				elapsed := now.Sub(*t)
				if elapsed < windowEnd && elapsed >= time.Duration(4500+1000*injected.Load())*ms {
					injected.Add(1)
					continue
				}
			}
		}
		q <- packet{next.Add(delay), b}
	}
}

type frame struct {
	id   uint64
	b    []byte
	sent time.Time
	copy bool
}
type lane struct {
	gen            uint64
	idx            int
	server, client net.Conn
	tx             chan frame
	done           chan struct{}
}
type arrival struct {
	l  *lane
	id uint64
	at time.Time
	b  []byte
}
type pool struct {
	a, b          host
	ready, failed chan *lane
	arrivals      chan arrival
}

func newPool(loss bool, auth *session) *pool {
	p := &pool{endpoint("fd01::1", 1500), endpoint("fd01::2", 1500), make(chan *lane, lanes), make(chan *lane, 32), make(chan arrival, 16384)}
	go path(p.a, p.b, 20*ms, true, loss)
	go path(p.b, p.a, 150*ms, false, false)
	for i := 0; i < lanes; i++ {
		addr := netip.AddrPortFrom(p.a.addr, uint16(9000+i))
		ln, e := p.a.stack.ListenTCPAddrPort(addr)
		must(e)
		go p.maintain(i, addr, ln, auth)
	}
	return p
}

// One supervisor per slot. Failed dial attempts never block the scheduler.
func (p *pool) maintain(i int, addr netip.AddrPort, ln net.Listener, auth *session) {
	var generation uint64
	backoff := 25 * ms
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		c, e := p.b.stack.DialContextTCPAddrPort(ctx, addr)
		cancel()
		if e != nil {
			time.Sleep(backoff)
			backoff = min(backoff*2, time.Second)
			continue
		}
		s, e := ln.Accept()
		if e != nil {
			c.Close()
			time.Sleep(backoff)
			continue
		}
		if s.RemoteAddr().String() != c.LocalAddr().String() {
			c.Close()
			s.Close()
			continue
		}
		generation++
		var client net.Conn = c
		if auth != nil {
			client, s, e = auth.bindDown(c, s, i, generation)
			if e != nil {
				time.Sleep(backoff)
				backoff = min(backoff*2, time.Second)
				continue
			}
		}
		backoff = 25 * ms
		l := &lane{generation, i, s, client, make(chan frame, 900), make(chan struct{})}
		go p.reader(l)
		go p.writer(l)
		p.ready <- l
		<-l.done
		disconnect(s)
		c.Close()
		time.Sleep(backoff)
	}
}
func (p *pool) reader(l *lane) {
	defer func() { p.failed <- l }()
	var h [10]byte
	for {
		if _, e := io.ReadFull(l.client, h[:]); e != nil {
			return
		}
		n := int(be.Uint16(h[8:]))
		if n < 32 || n > 1500 {
			panic("bad frame")
		}
		b := make([]byte, n)
		if _, e := io.ReadFull(l.client, b); e != nil {
			return
		}
		p.arrivals <- arrival{l, be.Uint64(h[:]), time.Now(), b}
	}
}
func (p *pool) writer(l *lane) {
	defer func() { p.failed <- l }()
	for {
		select {
		case <-l.done:
			return
		case f := <-l.tx:
			b := make([]byte, len(f.b)+10)
			be.PutUint64(b, f.id)
			be.PutUint16(b[8:], uint16(len(f.b)))
			copy(b[10:], f.b)
			l.server.SetWriteDeadline(time.Now().Add(time.Second))
			if k, e := l.server.Write(b); e != nil || k != len(b) {
				return
			}
		}
	}
}
