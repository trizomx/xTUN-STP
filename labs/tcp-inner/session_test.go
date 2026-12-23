package main

import (
	"crypto/tls"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func pairForTest(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	c, e := net.Dial("tcp4", ln.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	d, e := ln.Accept()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { d.Close() })
	return c, d
}
func established(t *testing.T) *session {
	s := newSession()
	a, b := s.bindUp(pairForTest(t))
	if a.(*tls.Conn).ConnectionState().Version != tls.VersionTLS13 || len(b.(*tls.Conn).ConnectionState().VerifiedChains) == 0 {
		t.Fatal("unverified control")
	}
	return s
}
func TestClientAndServerTrust(t *testing.T) {
	for _, which := range []string{"server", "client", "absent"} {
		t.Run(which, func(t *testing.T) {
			s := newSession()
			switch which {
			case "server":
				s.client.RootCAs = newSession().client.RootCAs
			case "client":
				s.server.ClientCAs = newSession().server.ClientCAs
			case "absent":
				s.client.Certificates = nil
			}
			if _, _, e := s.pair(pairForTest(t)); e == nil {
				t.Fatal("unauthenticated peer accepted")
			}
		})
	}
}
func TestBoundReconnect(t *testing.T) {
	s := established(t)
	for _, step := range []struct {
		slot int
		gen  uint64
		pass bool
	}{{0, 1, true}, {0, 1, false}, {0, 3, true}, {0, 2, false}, {1, 1, true}} {
		c, d := pairForTest(t)
		_, _, e := s.bindDown(c, d, step.slot, step.gen)
		if (e == nil) != step.pass {
			t.Fatalf("%+v: %v", step, e)
		}
	}
}
func TestCrossSession(t *testing.T) {
	s := established(t)
	saved := s.clientID
	s.clientID = established(t).clientID
	c, d := pairForTest(t)
	if _, _, e := s.bindDown(c, d, 0, 1); e == nil {
		t.Fatal("cross session")
	}
	s.clientID = saved
	c, d = pairForTest(t)
	if _, _, e := s.bindDown(c, d, 0, 1); e != nil {
		t.Fatal(e)
	}
}
func TestLaneBinding(t *testing.T) {
	s := established(t)
	c, d, e := s.pair(pairForTest(t))
	if e != nil {
		t.Fatal(e)
	}
	a, _, e := s.pair(pairForTest(t))
	if e != nil {
		t.Fatal(e)
	}
	want := proof(d, s.serverID, 1, 2)
	for _, bad := range [][]byte{proof(a, s.clientID, 1, 2), proof(c, s.clientID, 0, 2), proof(c, s.clientID, 1, 1), nil} {
		if s.admit(1, 2, bad, want) {
			t.Fatal("accepted unrelated proof")
		}
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	valid := proof(c, s.clientID, 1, 2)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.admit(1, 2, valid, want) {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal(successes.Load())
	}
}
func TestLatencyHistogram(t *testing.T) {
	var h histogram
	if h.p95() != -1 {
		t.Fatal("empty histogram")
	}
	for i := range 100 {
		h.add(time.Duration(i) * ms)
	}
	if h.p95() != 95 {
		t.Fatal(h.p95())
	}
}
