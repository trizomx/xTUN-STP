package main

import (
	"testing"
	"time"
)

func TestGate(t *testing.T) {
	now := time.Unix(1, 0)
	c := newController(3, now)
	q := [][]frame{{{1, now.Add(-56 * ms)}}, make([]frame, 32), {{2, now}}}
	if c.pick(q, -1, now) != 2 || c.pick(q, 2, now) != -1 {
		t.Fatal("age or credit gate failed")
	}
	q[0] = nil
	if c.pick(q, -1, now) != 0 {
		t.Fatal("stalled lane did not recover")
	}
}
func TestLearning(t *testing.T) {
	now := time.Unix(1, 0)
	c := newController(2, now)
	for k := 1; k <= 24; k++ {
		c.delivered[0] = 1000
		c.advance(now.Add(time.Duration(k) * 50 * ms))
		if c.delivered[0] != 0 {
			t.Fatal("stale sample")
		}
	}
	if c.credit[0] != 800 || c.credit[1] != 16 {
		t.Fatal(c.credit)
	}
}
