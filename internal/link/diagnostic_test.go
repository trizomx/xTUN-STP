package link

import (
	"bytes"
	"testing"
	"time"
)

func TestDiagnosticEcho(t *testing.T) {
	key := bytes.Repeat([]byte{4}, 32)
	n := bytes.Repeat([]byte{5}, 16)
	r := NewReceiver(key)
	s := Interval{MS: 5000, Wire: 861, Errors: 3, Packets: 6}
	p := DiagnosticPong(key, n, s)
	if got := r.ReadDiagnostic(p, n); got == nil || *got != s {
		t.Fatal(got)
	}
	if r.ReadDiagnostic(p, key[:16]) != nil {
		t.Fatal("stale nonce")
	}
	p[22] ^= 1
	if r.ReadDiagnostic(p, n) != nil {
		t.Fatal("modified stats")
	}
}
func TestMeterCounts(t *testing.T) {
	m := NewMeter()
	p := make([]byte, 100)
	copy(p, "XT4D")
	for i := byte(0); i < 3; i++ {
		p[15] = i
		m.Frame(p, false)
	}
	m.Frame(p, true)
	m.WGBytes(60)
	m.Dequeue(time.Now().Add(-time.Millisecond), 12)
	s := m.Snapshot(4)
	if s.Depth != 4 || s.Peak != 12 || s.P95us < 1000 || s.Packets != 3 || s.Errors != 1 || s.Wire != 300 || s.WG != 60 || s.FEC != 100 || s.Retry != 100 {
		t.Fatal(s)
	}
	if v := m.Snapshot(0); v.Wire != 0 || v.P95us != 0 || v.Errors != 0 {
		t.Fatal(v)
	}
}
func TestWindowIndependent(t *testing.T) {
	r := NewReceiver(nil)
	copy(r.state[:], []byte{1, 0, 4, 2, 0, 1, 0})
	r.settle(3)
	if s := r.LossWindow(); s.Total != 3 || s.Lost != 2 || s.Residual != 1 || s.Longest != 2 {
		t.Fatal(s)
	}
	r.settle(7)
	if s := r.LossWindow(); s.Total != 4 || s.Lost != 3 || s.Residual != 2 || s.Longest != 4 {
		t.Fatal(s)
	}
	if r.sample.Total != 7 || r.sample.Residual != 3 {
		t.Fatal("feedback changed")
	}
}
