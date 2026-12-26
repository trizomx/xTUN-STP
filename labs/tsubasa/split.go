// Package split adapts one Tsubasa session to a framed uplink and a datagram return.
// The caller must authenticate the stream and bind the UDP peer before use.
package split

import (
	"context"
	"errors"
	"io"
	"net"

	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/trizomx/xtun/internal/link"
)

// Upload runs on the client. Every upstream wire packet, including reports,
// is framed on A. The caller owns the stream and must close it on cancellation.
func Upload(src *net.UDPConn, a io.Writer, peer func(*net.UDPAddr) bool) error {
	b := make([]byte, 65535)
	for {
		n, p, e := src.ReadFromUDP(b)
		if e != nil {
			return e
		}
		if !peer(p) {
			continue
		}
		if e = link.Write(a, link.Payload, b[:n]); e != nil {
			return e
		}
	}
}

// Inject runs on C. Write to the local Tsubasa server through the same
// session socket used to collect its replies for B.
func Inject(a io.Reader, dst *net.UDPConn, server *net.UDPAddr) error {
	for {
		k, b, e := link.Read(a)
		if e != nil {
			return e
		}
		if k != link.Payload || len(b) == 0 {
			return errors.New("invalid uplink frame")
		}
		if _, e = dst.WriteToUDP(b, server); e != nil {
			return e
		}
	}
}

// DatagramConfig keeps upstream's adaptation and HARQ on. The key must be
// session-specific and shared over an authenticated channel.
func DatagramConfig(key []byte) relay.Config {
	return relay.Config{PSK: key, MaxWire: 1452, Transport: "udp", Measure: true, Reorder: true, FEC: relay.FECConfig{Enabled: true, HARQ: true}}
}

// RunServer runs the unmodified Tsubasa relay in process on C. Its local
// upstream can be a WireGuard listener or the benchmark's datagram sink.
func RunServer(ctx context.Context, server *net.UDPConn, backend *net.UDPAddr, cfg relay.Config) error {
	return relay.NewServer(server, backend, cfg).Run(ctx)
}

// StartClient exposes the relay on the local UDP socket until cancellation.
func StartClient(ctx context.Context, local *net.UDPConn, front *net.UDPAddr, cfg relay.Config) (*relay.Client, error) {
	c := relay.NewClient(local, front, cfg, 0)
	return c, c.Start(ctx)
}

// ReturnReader filters replies by the session's local relay address.
// Send its packets on B, delivering them at the client from the front socket.
func ReturnReader(back *net.UDPConn, server *net.UDPAddr) func([]byte) (int, error) {
	return func(b []byte) (int, error) {
		for {
			n, from, e := back.ReadFromUDP(b)
			if e != nil {
				return 0, e
			}
			if from.AddrPort() == server.AddrPort() {
				return n, nil
			}
		}
	}
}
