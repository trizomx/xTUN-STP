package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"github.com/trizomx/xtun/internal/link"
	"net"
	"testing"
	"time"
)

func TestSixLanes(t *testing.T) {
	pair, e := identity(t.TempDir() + "/test.pem")
	if e != nil {
		t.Fatal(e)
	}
	cert, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	cfg := &tls.Config{ServerName: "xtund.invalid", RootCAs: roots, MinVersion: tls.VersionTLS13}
	server := &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13}
	wg, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer wg.Close()
	backend = wg.LocalAddr().(*net.UDPAddr)

	down, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer down.Close()
	connections := make(chan net.Conn, 32)
	go func() {
		for {
			c, e := down.Accept()
			if e != nil {
				return
			}
			connections <- c
			go attach(c)
		}
	}()
	up, e := tls.Listen("tcp", "127.0.0.1:0", server)
	if e != nil {
		t.Fatal(e)
	}
	defer up.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if c, e := up.Accept(); e == nil {
			serve(c)
		}
	}()
	c, e := tls.Dial("tcp", up.Addr().String(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	key, e := link.Key(c)
	if e != nil {
		t.Fatal(e)
	}
	link.Write(c, link.Hello, nil)
	link.Write(c, link.Configure, []byte(`{"transport":"xhttp6-v2"}`))
	k, id, e := link.Read(c)
	if k != link.Session || e != nil {
		t.Fatal(k, e)
	}
	dial := func(ctx context.Context, _ byte) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", down.Addr().String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, e := link.DialLane(ctx, dial, make([]byte, 32), id, 0, 1); e == nil {
		t.Fatal("wrong uplink accepted")
	}
	<-connections
	active := make(chan int, 32)
	got := make(chan []byte, 2048)
	pong := make(chan []byte, 1)
	writes := make(chan linkWrite, 1024)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case v := <-writes:
				if link.Write(c, v.k, v.b) != nil {
					return
				}
			}
		}
	}()
	send := func(k byte, b []byte) error {
		select {
		case writes <- linkWrite{k, b}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	rx := link.TCPReceiver{Dial: dial, Active: func(n int) { active <- n }, Send: send, Deliver: func(b []byte) { got <- b }, Pong: func(b []byte) { pong <- b }}
	go rx.Run(ctx, key, id)
	if k, _, e = link.Read(c); e != nil || k != link.Ready {
		t.Fatal(k, e)
	}
	wait := func(want int) {
		t.Helper()
		for {
			select {
			case n := <-active:
				if n == want {
					return
				}
			case <-ctx.Done():
				t.Fatal("active", want)
			}
		}
	}
	wait(6)
	ask := bytes.Repeat([]byte{1}, 148)
	send(link.Payload, ask)
	wg.SetDeadline(time.Now().Add(6 * time.Second))
	buf := make([]byte, 2048)
	n, a, e := wg.ReadFromUDP(buf)
	if e != nil || !bytes.Equal(buf[:n], ask) {
		t.Fatal("up", e)
	}
	for i := 0; i < 1200; i++ {
		if i == 600 {
			(<-connections).Close()
			wait(5)
			wait(6)
		}
		data := make([]byte, 1200)
		binary.BigEndian.PutUint64(data, uint64(i))
		if _, e = wg.WriteToUDP(data, a); e != nil {
			t.Fatal(e)
		}
		if i%40 == 39 {
			// Delays beyond the reorder deadline permit late delivery.
			// Assert exactly-once receipt for every sequence in this batch.
			seen := map[int]bool{}
			for j := i - 39; j <= i; j++ {
				select {
				case b := <-got:
					seq := int(binary.BigEndian.Uint64(b))
					if seq < i-39 || seq > i || seen[seq] {
						t.Fatal("unexpected or duplicate sequence", seq)
					}
					seen[seq] = true
				case <-ctx.Done():
					t.Fatal("missing", j)
				}
			}
		}
	}
	send(link.Ping, ask[:16])
	select {
	case b := <-pong:
		if !bytes.Equal(b, ask[:16]) {
			t.Fatal("pong")
		}
	case <-ctx.Done():
		t.Fatal("no pong")
	}
	c.Close()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("session not closed")
	}
}

type linkWrite struct {
	k byte
	b []byte
}
