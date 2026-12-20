package link

import (
	"bytes"
	"testing"
	"time"
)

func TestSelectiveRecovery(t *testing.T) {
	key := bytes.Repeat([]byte{3}, 32)
	now := time.Now()
	var packets [][]byte
	cache := NewCache(key, func(p []byte) error { packets = append(packets, bytes.Clone(p)); return nil })
	opts, _ := ParseOptions(map[string]any{"mode": "off"})
	enc := NewEncoder(opts, key, cache.Send)
	rx := NewARQReceiver(key, 5)
	for i := 0; i < 4; i++ {
		b := bytes.Repeat([]byte{4}, 72)
		b[1] = byte(i)
		if err := enc.Push(b, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, i := range []int{0, 2} {
		if out := rx.Accept(packets[i], now); len(out) != 1 || int(out[0][1]) != i {
			t.Fatal("normal packet blocked")
		}
	}
	if err := cache.Tail(); err != nil {
		t.Fatal(err)
	}
	rx.Tail(packets[4], now)
	if ids, _ := rx.Requests(now.Add(time.Millisecond), 40); len(ids) > 0 {
		t.Fatal("early request")
	}
	at := now.Add(30 * time.Millisecond)
	ids, _ := rx.Requests(at, 40)
	if len(ids) != 16 {
		t.Fatal("missing interior or tail gap")
	}
	if err := cache.Resend(ids, at); err != nil {
		t.Fatal(err)
	}
	if len(packets) != 7 {
		t.Fatal("retry count")
	}
	for _, p := range packets[5:] {
		if out := rx.Accept(p, at); len(out) != 1 || out[0][1]%2 != 1 {
			t.Fatal("retry not delivered")
		}
		if len(rx.Accept(p, at)) != 0 {
			t.Fatal("duplicate retry")
		}
	}
	if ids, _ := rx.Requests(now.Add(time.Second), 40); len(ids) != 0 {
		t.Fatal("already repaired")
	}
	s := rx.Report(now.Add(time.Second))
	if !s.ARQ || s.Requests != 2 || s.Retransmitted != 2 || s.Lost != 2 || s.Residual != 0 || s.Total != 4 {
		t.Fatal(s)
	}
	if len(rx.Accept(packets[1], now.Add(time.Second))) != 0 {
		t.Fatal("late duplicate")
	}
}

func TestFECBeforeNack(t *testing.T) {
	now := time.Now()
	key := bytes.Repeat([]byte{4}, 32)
	o, _ := ParseOptions(map[string]any{"mode": "fixed", "data-shards": 4, "parity-shards": 1})
	var packets [][]byte
	enc := NewEncoder(o, key, func(b []byte) error { packets = append(packets, b); return nil })
	for i := 0; i < 4; i++ {
		if err := enc.Push(bytes.Repeat([]byte{4}, 48), now); err != nil {
			t.Fatal(err)
		}
	}
	rx := NewARQReceiver(key, 5)
	for _, i := range []int{0, 2, 3, 4} {
		rx.Accept(packets[i], now)
	}
	if ids, _ := rx.Requests(now.Add(time.Second/10), 20); len(ids) != 0 {
		t.Fatal("unnecessary repair")
	}
	if s := rx.Report(now.Add(time.Second)); s.Recovered != 1 || s.Residual != 0 {
		t.Fatal(s)
	}
}

func TestNackBounds(t *testing.T) {
	now := time.Now()
	key := bytes.Repeat([]byte{1}, 32)
	var packets [][]byte
	cache := NewCache(key, func(b []byte) error { packets = append(packets, b); return nil })
	o, _ := ParseOptions(map[string]any{"mode": "off"})
	enc := NewEncoder(o, key, cache.Send)
	if err := enc.Push(bytes.Repeat([]byte{4}, 48), now); err != nil {
		t.Fatal(err)
	}
	if err := cache.Tail(); err != nil {
		t.Fatal(err)
	}
	rx := NewARQReceiver(key, 5)
	bad := bytes.Clone(packets[1])
	bad[8] ^= 1
	rx.Tail(bad, now)
	if _, active := rx.Requests(now, 0); active {
		t.Fatal("forged tail")
	}
	rx.Tail(packets[1], now)
	for _, ms := range []int{25, 26, 160, 360, 1200} {
		at := now.Add(time.Duration(ms) * time.Millisecond)
		ids, _ := rx.Requests(at, 50)
		if (ms == 25 || ms == 160) != (len(ids) == 8) {
			t.Fatal(ms)
		}
		if err := cache.Resend(make([]byte, 8), at); err != nil {
			t.Fatal(err)
		}
	}
	if len(packets) != 4 {
		t.Fatal("server limit")
	}
	if cache.Resend(make([]byte, 8*maxRequest+1), now) == nil {
		t.Fatal("oversized request")
	}
	if s := rx.Report(now.Add(2 * time.Second)); s.Residual != 1 || s.Requests != 2 {
		t.Fatal(s)
	}
}
