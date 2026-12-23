package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math/big"
	"net"
	"sync"
	"time"
)

// One pair of endpoints per lab run. Trust anchors live in memory only.
type session struct {
	client, server     *tls.Config
	clientID, serverID []byte
	mu                 sync.Mutex
	last               [lanes]uint64
}

func labIdentity(name string, usage x509.ExtKeyUsage) (tls.Certificate, *x509.CertPool) {
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	must(e)
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{name}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage}}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	must(e)
	leaf, e := x509.ParseCertificate(der)
	must(e)
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, roots
}
func newSession() *session {
	c, ca := labIdentity("phone.test", x509.ExtKeyUsageClientAuth)
	s, sa := labIdentity("relay.test", x509.ExtKeyUsageServerAuth)
	return &session{
		client: &tls.Config{MinVersion: tls.VersionTLS13, ServerName: "relay.test", RootCAs: sa, Certificates: []tls.Certificate{c}},
		server: &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: ca, Certificates: []tls.Certificate{s}, SessionTicketsDisabled: true},
	}
}

// Both ends run locally, on opposite sides of the network model.
func (s *session) pair(client, server net.Conn) (*tls.Conn, *tls.Conn, error) {
	c, d := tls.Client(client, s.client), tls.Server(server, s.server)
	until := time.Now().Add(4 * time.Second)
	c.SetDeadline(until)
	d.SetDeadline(until)
	done := make(chan error, 1)
	go func() { done <- d.Handshake() }()
	e := c.Handshake()
	if e != nil {
		client.Close()
	}
	if err := <-done; err != nil {
		e = err
	}
	if e != nil {
		client.Close()
		server.Close()
		return nil, nil, e
	}
	c.SetDeadline(time.Time{})
	d.SetDeadline(time.Time{})
	return c, d, nil
}
func exportID(c *tls.Conn, label string, ctx []byte) []byte {
	state := c.ConnectionState()
	key, e := state.ExportKeyingMaterial("EXPORTER-xtun-lab-"+label, ctx, 32)
	must(e)
	return key
}
func (s *session) bindUp(c, d net.Conn) (net.Conn, net.Conn) {
	a, b, e := s.pair(c, d)
	must(e)
	s.clientID = exportID(a, "up", nil)
	s.serverID = exportID(b, "up", nil)
	return a, b
}
func proof(c *tls.Conn, up []byte, slot int, gen uint64) []byte {
	ctx := make([]byte, 41)
	copy(ctx, up)
	ctx[32] = byte(slot)
	be.PutUint64(ctx[33:], gen)
	return exportID(c, "return", ctx)
}
func (s *session) admit(i int, gen uint64, got, want []byte) bool {
	if i < 0 || i >= lanes || len(want) != 32 || subtle.ConstantTimeCompare(got, want) != 1 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen <= s.last[i] {
		return false
	}
	s.last[i] = gen
	return true
}
func (s *session) bindDown(c, d net.Conn, i int, gen uint64) (net.Conn, net.Conn, error) {
	if len(s.clientID) != 32 || len(s.serverID) != 32 {
		return nil, nil, errors.New("no control session")
	}
	a, b, e := s.pair(c, d)
	if e != nil {
		return nil, nil, e
	}
	deadline := time.Now().Add(3 * time.Second)
	a.SetWriteDeadline(deadline)
	b.SetReadDeadline(deadline)
	var hdr [41]byte
	hdr[0] = byte(i)
	be.PutUint64(hdr[1:], gen)
	copy(hdr[9:], proof(a, s.clientID, i, gen))
	done := make(chan error, 1)
	go func() { _, err := a.Write(hdr[:]); done <- err }()
	var msg [41]byte
	_, e = io.ReadFull(b, msg[:])
	if err := <-done; err != nil {
		e = err
	}
	if e != nil || msg[0] != byte(i) || be.Uint64(msg[1:]) != gen || !s.admit(i, gen, msg[9:], proof(b, s.serverID, i, gen)) {
		c.Close()
		d.Close()
		return nil, nil, errors.New("invalid return binding")
	}
	a.SetWriteDeadline(time.Time{})
	b.SetReadDeadline(time.Time{})
	return a, b, nil
}
func disconnect(c net.Conn) {
	if t, ok := c.(*tls.Conn); ok {
		c = t.NetConn()
	}
	c.Close()
}
