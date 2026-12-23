package main

import (
	"reflect"
	"testing"
	"time"
)

func TestTimeoutRespondsToJitter(t *testing.T) {
	var e estimator
	if e.timeout() != 65*ms {
		t.Fatal(e)
	}
	for i := 0; i < 32; i++ {
		e.observe(43 * ms)
	}
	if e.timeout() != 53*ms {
		t.Fatal(e)
	}
	e.observe(285 * ms)
	if e.timeout() != 180*ms {
		t.Fatal(e)
	}
	for i := 0; i < 100; i++ {
		e.observe(45 * ms)
	}
	if d := e.timeout(); d < 53*ms || d > 55*ms {
		t.Fatal(d)
	}
}
func mock() *lane { return &lane{tx: make(chan frame, 4), done: make(chan struct{})} }
func TestGenerationIsolation(t *testing.T) {
	now := time.Unix(1, 0)
	var s slot
	old, fresh := mock(), mock()
	s.attach(old)
	s.send(frame{id: 1}, now)
	q := s.detach(old, now)
	if len(q) != 1 || q[0].id != 1 {
		t.Fatal(q)
	}
	s.attach(fresh)
	s.send(frame{id: 2, copy: true}, now)
	s.ack(arrival{l: old, id: 1}, now.Add(ms))
	if s.detach(old, now) != nil || s.l != fresh || len(s.pending) != 1 {
		t.Fatal("late callback")
	}
	s.ack(arrival{l: fresh, id: 2}, now.Add(100*ms))
	if s.est.mean != 0 || len(s.pending) != 0 {
		t.Fatal("copied RTT used")
	}
}
func TestLaneAdmission(t *testing.T) {
	now := time.Unix(1, 0)
	var g group
	if g.pick(now, -1) != nil {
		t.Fatal("offline")
	}
	g[1].attach(mock())
	g[2].attach(mock())
	g[1].send(frame{id: 1}, now.Add(-60*ms))
	if g.pick(now, -1) != &g[2] || g.pick(now, 2) != nil {
		t.Fatal("failed to isolate stall")
	}
	g[2].credit = 1
	g[2].send(frame{id: 2}, now)
	if g.pick(now, -1) != nil {
		t.Fatal("over credit")
	}
	g[1].ack(arrival{l: g[1].l, id: 1}, now)
	if g.pick(now, -1) != &g[1] {
		t.Fatal("did not recover")
	}
}
func TestOrderAndBound(t *testing.T) {
	var got []byte
	q := newReorder(func(b []byte) { got = append(got, b[0]) })
	put := func(i int) { b := make([]byte, 240); b[0] = byte(i); q.push(uint64(i), b) }
	now := time.Unix(1, 0)
	put(2)
	q.push(3, []byte{3})
	q.flush(now)
	if !reflect.DeepEqual(got, []byte{3}) {
		t.Fatal(got)
	}
	put(1)
	q.flush(now.Add(ms))
	if !reflect.DeepEqual(got, []byte{3, 1, 2}) {
		t.Fatal(got)
	}
	put(5)
	q.flush(now.Add(2 * ms))
	q.flush(now.Add(76 * ms))
	if len(got) != 3 {
		t.Fatal(got)
	}
	q.flush(now.Add(77 * ms))
	put(4)
	if !reflect.DeepEqual(got, []byte{3, 1, 2, 5, 4}) || len(q.waiting) != 0 {
		t.Fatal(got)
	}
}

func TestReorderDistanceBound(t *testing.T) {
	delivered := 0
	q := newReorder(func([]byte) { delivered++ })
	for i := uint64(2); i <= 2049; i++ {
		q.push(i, make([]byte, 1024))
	}
	q.flush(time.Unix(0, 0))
	if delivered != 2048 || len(q.waiting) != 0 {
		t.Fatal(delivered)
	}
}
func TestSixLaneRestart(t *testing.T) {
	var g group
	now := time.Now()
	var old [lanes]*lane
	for i := range g {
		old[i] = mock()
		g[i].attach(old[i])
		g[i].send(frame{id: uint64(i + 1)}, now)
	}
	var recovered []frame
	for i := range g {
		recovered = append(recovered, g[i].detach(old[i], now)...)
		recovered = append(recovered, g[i].detach(old[i], now)...)
	}
	if len(recovered) != lanes || g.pick(now, -1) != nil {
		t.Fatal("duplicate recovery or stale connection")
	}
	for i := range g {
		g[i].attach(mock())
	}
	for _, f := range recovered {
		g.pick(now, -1).send(f, now)
	}
	for i := range g {
		g[i].ack(arrival{l: old[i], id: uint64(i + 1)}, now)
		if len(g[i].pending) != 1 {
			t.Fatal(i)
		}
	}
}

func TestAheadRequiresTwoLivePeers(t *testing.T) {
	var g group
	now := time.Unix(0, 0)
	for i := 0; i < 3; i++ {
		g[i].attach(mock())
	}
	g[0].progress = now.Add(100 * ms)
	g[1].progress = now.Add(9 * ms)
	g[2].progress = now.Add(7 * ms)
	if ahead(&g, 0, now) {
		t.Fatal("source or premature feedback used")
	}
	g[2].progress = now.Add(8 * ms)
	if !ahead(&g, 0, now) {
		t.Fatal("missed independent progress")
	}
	g[2].detach(g[2].l, now)
	if ahead(&g, 0, now) {
		t.Fatal("offline peer counted")
	}
}

func TestFreezeUntilOriginalDrains(t *testing.T) {
	var g group
	s := &g[0]
	l := mock()
	s.attach(l)
	now := time.Unix(0, 0)
	s.send(frame{id: 1}, now.Add(-80*ms))
	s.send(frame{id: 2}, now.Add(-60*ms))
	s.frozen = true
	s.ack(arrival{l: l, id: 1}, now)
	if g.pick(now, -1) != nil || !s.frozen {
		t.Fatal("early reuse")
	}
	s.ack(arrival{l: l, id: 2}, now)
	if g.pick(now, -1) != s {
		t.Fatal("never returned")
	}
}
func TestTraceWrap(t *testing.T) {
	var d trace
	b := make([]byte, 60)
	b[0] = 0x45
	b[9] = 6
	b[32] = 0x50
	be.PutUint16(b[20:], 8081)
	for _, seq := range []uint32{0xfffffff0, 4, 24, 4, 44} {
		be.PutUint32(b[24:], seq)
		d.sample(b)
	}
	if d.segments != 5 || d.overlaps != 1 {
		t.Fatal(d)
	}
}
func TestCumulative(t *testing.T) {
	s := slot{}
	l := mock()
	l.gen = 3
	s.attach(l)
	now := time.Unix(0, 0)
	for _, id := range []uint64{12, 10, 12, 15} {
		s.send(frame{id: id}, now)
	}
	c := map[uint64]bool{}
	for _, r := range []receipt{{0, 2, 3}, {1, 3, 2}, {0, 3, 5}} {
		if s.cumulative(r, now, c, 15) != 0 {
			t.Fatal("accepted bad receipt")
		}
	}
	if s.cumulative(receipt{0, 3, 3}, now, c, 15) != 3 || len(c) != 2 || !c[10] || !c[12] || len(s.pending) != 1 {
		t.Fatal("prefix")
	}
	if s.cumulative(receipt{0, 3, 2}, now, c, 15) != 0 {
		t.Fatal("moved back")
	}
	if s.cumulative(receipt{0, 3, 4}, now, c, 15) != 1 || !c[15] {
		t.Fatal("tail")
	}
}
