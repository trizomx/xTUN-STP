package link

import (
	"bytes"
	"testing"
	"time"
)

func TestRankRepair(t *testing.T) {
	for _, drop := range []bool{false, true} {
		now := time.Now()
		key := make([]byte, 32)
		opts, _ := ParseOptions(map[string]any{"mode": "fixed", "data-shards": 4, "parity-shards": 1})
		var wire [][]byte
		cache := NewCache(key, func(p []byte) error { wire = append(wire, p); return nil })
		e := NewEncoder(opts, key, cache.Send)
		rx := NewARQReceiver(key, 5)
		rx.EnableOrdering()
		var got [][]byte
		for i := 0; i < 4; i++ {
			p := bytes.Repeat([]byte{4}, 100+i)
			p[1] = byte(i)
			if err := e.Push(p, now); err != nil {
				t.Fatal(err)
			}
		}
		for _, i := range []int{0, 3, 4} {
			got = append(got, rx.Accept(wire[i], now)...)
		}
		if len(got) != 1 {
			t.Fatal("hold")
		}
		got = append(got, rx.FlushOrder(now.Add(6*time.Millisecond))...)
		at := now.Add(20 * time.Millisecond)
		ids, _ := rx.Requests(at, 40)
		if len(ids) != 8 || be.Uint64(ids) != 1 {
			t.Fatal("expected only one NACK", ids)
		}
		if err := cache.Resend(ids, at); err != nil {
			t.Fatal(err)
		}
		if drop {
			at = now.Add(140 * time.Millisecond)
			ids, _ = rx.Requests(at, 40)
			if len(ids) != 16 {
				t.Fatal("fallback", ids)
			}
			if err := cache.Resend(ids, at); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range wire[5+btoi(drop):] {
			got = append(got, rx.Accept(p, at)...)
		}
		s := rx.Report(now.Add(time.Second))
		if len(got) != 4 || s.Hybrid != 1 || s.Deferred != 1 || s.Residual != 0 || s.Retransmitted != 1 {
			t.Fatal(s, len(got))
		}
		seen := map[byte]bool{}
		for _, p := range got {
			if seen[p[1]] || len(p) != 100+int(p[1]) {
				t.Fatal("corrupt")
			}
			seen[p[1]] = true
		}
	}
}
func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}
func TestOrderDeadline(t *testing.T) {
	r := NewReceiver(nil)
	r.EnableOrdering()
	now := time.Now()
	if len(r.deliver(nil, 1, []byte{1}, now)) != 0 {
		t.Fatal("early")
	}
	out := r.deliver(nil, 0, []byte{0}, now.Add(time.Millisecond))
	if len(out) != 2 || out[0][0] != 0 || out[1][0] != 1 || !r.OrderDeadline().IsZero() {
		t.Fatal(out)
	}
	r.deliver(nil, 4, []byte{4}, now)
	end := r.OrderDeadline()
	r.deliver(nil, 3, []byte{3}, now.Add(time.Millisecond))
	if end != r.OrderDeadline() {
		t.Fatal("moved deadline")
	}
	out = r.FlushOrder(end)
	if len(out) != 2 || out[0][0] != 3 || out[1][0] != 4 {
		t.Fatal(out)
	}
	if len(r.deliver(nil, 2, []byte{2}, end)) != 1 {
		t.Fatal("late repair blocked")
	}
}
func TestBurstAdapt(t *testing.T) {
	o, _ := ParseOptions(nil)
	e := NewEncoder(o, nil, nil)
	for _, loss := range []uint64{9, 10, 15} {
		if e.Adapt(Sample{Total: 100, Lost: loss, Jitter: 90}) != nil || e.k != 10 || e.m != 3 {
			t.Fatal(loss, e.k, e.m)
		}
	}
	for i := 0; i < 18; i++ {
		e.Adapt(Sample{Total: 1000})
	}
	if e.m != 0 {
		t.Fatal("did not decay")
	}
}
