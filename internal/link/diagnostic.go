package link

import (
	"bytes"
	"crypto/hmac"
	"encoding/json"
	"sync"
	"time"
)

// Meter measures xTUN payloads, excluding IP, UDP and probe headers.
type TimedPacket struct {
	Data []byte
	At   time.Time
}
type Interval struct {
	MS, WG, Wire, FEC, Retry, Packets, Errors, Depth, Peak, P95us, Dequeued int64
}
type Meter struct {
	mu    sync.Mutex
	since time.Time
	v     Interval
	hist  [20]int64
}

func NewMeter() *Meter { return &Meter{since: time.Now()} }
func (m *Meter) Frame(p []byte, failed bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if failed {
		m.v.Errors++
		return
	}
	if len(p) < header+tag || string(p[:4]) != "XT4D" {
		return
	}
	m.v.Wire += int64(len(p))
	m.v.Packets++
	switch p[15] {
	case 1:
		m.v.FEC += int64(len(p))
	case 2:
		m.v.Retry += int64(len(p))
	}
}
func (m *Meter) WGBytes(n int) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.v.WG += int64(n)
	m.mu.Unlock()
}
func (m *Meter) Dequeue(at time.Time, depth int) {
	if m == nil || at.IsZero() {
		return
	}
	us := time.Since(at).Microseconds()
	i := 0
	for i < len(m.hist)-1 && us > (1<<i) {
		i++
	}
	m.mu.Lock()
	m.hist[i]++
	m.v.Dequeued++
	if int64(depth) > m.v.Peak {
		m.v.Peak = int64(depth)
	}
	m.mu.Unlock()
}
func (m *Meter) Snapshot(depth int) Interval {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	v := m.v
	v.MS = now.Sub(m.since).Milliseconds()
	v.Depth = int64(depth)
	if v.Peak < v.Depth {
		v.Peak = v.Depth
	}
	target := (v.Dequeued*95 + 99) / 100
	if target > 0 {
		for i, n := range m.hist {
			target -= n
			if target <= 0 {
				v.P95us = 1 << i
				break
			}
		}
	}
	m.v = Interval{}
	m.hist = [20]int64{}
	m.since = now
	return v
}

type LossWindow struct{ Total, Lost, Residual, Longest uint64 }

func (r *Receiver) LossWindow() LossWindow {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.interval
	r.interval = LossWindow{}
	return v
}
func (r *Receiver) recordLoss(n uint64, original, residual bool) {
	r.interval.Total += n
	if original {
		r.run = 0
		return
	}
	r.interval.Lost += n
	if residual {
		r.interval.Residual += n
	}
	r.run += n
	if r.run > r.interval.Longest {
		r.interval.Longest = r.run
	}
}

// Only negotiated UDP sessions extend an existing echo. The nonce, stats
// and dedicated frame prefix are authenticated with the session key.
func DiagnosticPong(key, nonce []byte, v Interval) []byte {
	payload, _ := json.Marshal(v)
	p := append([]byte("XT1Q"), nonce...)
	p = append(p, payload...)
	return append(p, mac(key, p)...)
}
func (r *Receiver) ReadDiagnostic(p, nonce []byte) *Interval {
	if len(nonce) != 16 || len(p) <= 20+tag || len(p) > 512 || string(p[:4]) != "XT1Q" || !bytes.Equal(nonce, p[4:20]) {
		return nil
	}
	end := len(p) - tag
	if !hmac.Equal(mac(r.key, p[:end]), p[end:]) {
		return nil
	}
	var v Interval
	if json.Unmarshal(p[20:end], &v) != nil || v.MS < 1 {
		return nil
	}
	return &v
}

type Diagnostic struct {
	Family string
	Client Interval
	Server *Interval
	Loss   LossWindow
	RTT    int64
}
