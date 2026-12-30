package main

import (
	"context"
	"io"
	"log"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/metacubex/mipstack"
)

var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
}

func publicTarget(dst netip.AddrPort, local map[netip.Addr]bool) bool {
	a := dst.Addr()
	if dst.Port() == 0 || !a.Is4() || !a.IsGlobalUnicast() || a.IsPrivate() || local[a] {
		return false
	}
	for _, p := range reserved {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

func attachFlows(ctx context.Context, s *mipstack.Stack) error {
	addresses, e := net.InterfaceAddrs()
	if e != nil {
		return e
	}
	local := map[netip.Addr]bool{}
	for _, a := range addresses {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			local[p.Addr().Unmap()] = true
		}
	}
	var reportTCP sync.Once
	slots := make(chan struct{}, 256)
	reserve := func(dst netip.AddrPort) bool {
		if !publicTarget(dst, local) {
			return false
		}
		select {
		case slots <- struct{}{}:
			return true
		default:
			return false
		}
	}
	run := func(in net.Conn, network string, dst netip.AddrPort) {
		defer func() { <-slots }()
		defer in.Close()
		d := net.Dialer{Timeout: 8 * time.Second}
		out, err := d.DialContext(ctx, network, dst.String())
		if err != nil {
			return
		}
		defer out.Close()
		stop := context.AfterFunc(ctx, func() { out.Close(); in.Close() })
		defer stop()
		if u, ok := out.(*net.UDPConn); ok {
			u.SetReadBuffer(512 << 10)
			bridgeUDP(in, u)
			return
		}
		bridgeTCP(in, out)
	}
	_, e = mipstack.NewTCPForwarder(s, mipstack.TCPForwarderOptions{MaxInFlight: 64}, func(r *mipstack.TCPForwarderRequest) {
		dst := r.Flow().Destination
		if !reserve(dst) {
			r.Reject()
			return
		}
		deadline, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		in, err := r.Accept(deadline)
		if err != nil {
			<-slots
			return
		}
		reportTCP.Do(func() { log.Printf("inner TCP active: cc=%s", in.Info().CongestionControl) })
		go run(in, "tcp4", dst)
	})
	if e != nil {
		return e
	}
	_, e = mipstack.NewUDPForwarder(s, mipstack.UDPForwarderOptions{}, func(r *mipstack.UDPForwarderRequest) {
		dst := r.Flow().Destination
		if !reserve(dst) {
			r.Drop()
			return
		}
		in, err := r.Accept()
		if err != nil {
			<-slots
			return
		}
		go run(in, "udp4", dst)
	})
	return e
}

func bridgeUDP(in, out net.Conn) {
	copyPackets := func(dst, src net.Conn) {
		defer dst.Close()
		buf := make([]byte, 65535)
		for {
			n, e := src.Read(buf)
			if e != nil {
				return
			}
			out.SetReadDeadline(time.Now().Add(90 * time.Second))
			if _, e = dst.Write(buf[:n]); e != nil {
				return
			}
		}
	}
	go copyPackets(out, in)
	copyPackets(in, out)
}

func bridgeTCP(in, out net.Conn) {
	done := make(chan struct{})
	pump := func(dst, src net.Conn) {
		if _, e := io.Copy(dst, src); e != nil {
			src.Close()
			dst.Close()
			return
		}
		dst.(interface{ CloseWrite() error }).CloseWrite()
		dst.SetReadDeadline(time.Now().Add(90 * time.Second))
	}
	go func() { defer close(done); pump(out, in) }()
	pump(in, out)
	<-done
}
