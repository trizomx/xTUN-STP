package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/metacubex/sing-shadowsocks/shadowaead"
	M "github.com/metacubex/sing/common/metadata"
	N "github.com/metacubex/sing/common/network"
)

const ssCipher = "chacha20-ietf-poly1305"

func newSSConfig() (string, error) {
	var key [24]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", err
	}
	for i := 0; i < 16; i++ {
		l, err := net.Listen("tcp4", "0.0.0.0:0")
		if err != nil {
			return "", err
		}
		port := l.Addr().(*net.TCPAddr).Port
		l.Close()
		if port >= 1024 && port != 38492 && port != 58800 && port != 38080 {
			return fmt.Sprintf("%d %s", port, base64.RawURLEncoding.EncodeToString(key[:])), nil
		}
	}
	return "", errors.New("no free SS port")
}

type ssIngress struct {
	target netip.AddrPort
	config *tls.Config
}

func (h ssIngress) NewConnection(_ context.Context, c net.Conn, m M.Metadata) error {
	if m.Destination.Fqdn != "" || m.Destination.Addr != h.target.Addr() || m.Destination.Port != h.target.Port() {
		return net.ErrClosed
	}
	// No outbound dial. Only the normal authenticated xtund session is reachable.
	serve(tls.Server(c, h.config))
	return nil
}
func (ssIngress) NewPacketConnection(context.Context, N.PacketConn, M.Metadata) error {
	return net.ErrClosed
}
func (ssIngress) NewError(context.Context, error) {}

func startSS(path string, target netip.AddrPort, cfg *tls.Config, slots chan struct{}) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	f := strings.Fields(string(raw))
	bad := errors.New("invalid SS credential or target")
	if len(f) != 2 || target.Addr() != netip.MustParseAddr("127.0.0.1") || target.Port() == 0 {
		return bad
	}
	port, err := strconv.ParseUint(f[0], 10, 16)
	if err != nil || port < 1024 || port == 38492 {
		return bad
	}
	key, err := base64.RawURLEncoding.DecodeString(f[1])
	if err != nil || len(key) != 24 {
		return bad
	}
	svc, err := shadowaead.NewService(ssCipher, nil, f[1], 60, ssIngress{target, cfg})
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return err
	}
	log.Printf("SS TCP listening on port %d, xtund only", port)
	go func() {
		defer l.Close()
		gate := make(chan struct{}, 16)
		for {
			c, e := l.Accept()
			if e != nil {
				log.Print("SS listener stopped")
				return
			}
			select {
			case gate <- struct{}{}:
			default:
				c.Close()
				continue
			}
			select {
			case slots <- struct{}{}:
			default:
				<-gate
				c.Close()
				continue
			}
			go func() {
				defer func() { c.Close(); <-slots; <-gate }()
				c.SetDeadline(time.Now().Add(8 * time.Second))
				_ = svc.NewConnection(context.Background(), c, M.Metadata{})
			}()
		}
	}()
	return nil
}
