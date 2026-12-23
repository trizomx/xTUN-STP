package main

import (
	"math"
	"time"
)

type estimator struct{ mean, jitter float64 }

func (e *estimator) observe(d time.Duration) {
	x := float64(d) / 1e6
	if e.mean == 0 {
		e.mean = x
		e.jitter = x / 8
		return
	}
	e.jitter = .75*e.jitter + .25*math.Abs(x-e.mean)
	e.mean = .875*e.mean + .125*x
}
func (e estimator) timeout() time.Duration {
	if e.mean == 0 {
		return 65 * ms
	}
	return time.Duration(max(53., min(180., e.mean+max(9., 4*e.jitter))) * 1e6)
}

type slot struct {
	acknowledged    uint64
	frozen, blocked bool
	l               *lane
	pending         []frame
	est             estimator
	progress, down  time.Time
	credit, acked   int
}

func (s *slot) attach(l *lane) { *s = slot{l: l, credit: 32} }
func (s *slot) detach(l *lane, now time.Time) []frame {
	if l == nil || l != s.l {
		return nil
	}
	close(l.done)
	q := s.pending
	*s = slot{down: now}
	return q
}
func (s *slot) ack(a arrival, now time.Time) {
	if s.l != a.l || len(s.pending) == 0 {
		return
	}
	f := s.pending[0]
	if f.id != a.id {
		panic("feedback order")
	}
	s.pending = s.pending[1:]
	if len(s.pending) == 0 || now.Sub(s.pending[0].sent) < 52*ms {
		s.blocked = false
		s.frozen = false
	}
	s.progress = f.sent
	s.acked++
	if !f.copy {
		s.est.observe(now.Sub(f.sent))
	}
}
func (s *slot) send(f frame, now time.Time) {
	f.sent = now
	s.pending = append(s.pending, f)
	s.l.tx <- f
}
func (s *slot) refresh(d time.Duration) {
	n := int(float64(s.acked) * float64(50*ms) / float64(d))
	s.credit = max(16, min(800, max(s.credit*9/10, min(s.credit*3/2, n*5/4+8))))
	s.acked = 0
}

type group [lanes]slot

func (g *group) pick(now time.Time, except int) *slot {
	best := 1000
	var choice *slot
	for i := range g {
		s := &g[i]
		n := len(s.pending)
		if s.frozen || i == except || s.l == nil || n >= s.credit || n >= best || n > 0 && now.Sub(s.pending[0].sent) > 55*ms {
			continue
		}
		best = n
		choice = s
	}
	return choice
}

// Cumulative receipts refer to lane positions, not global frame IDs.
// Global IDs can repeat after recovery or go backwards on a repair lane.
func (s *slot) cumulative(r receipt, now time.Time, confirmed map[uint64]bool, high uint64) int {
	if s.l == nil || s.l.gen != r.gen || s.l.idx != r.idx || r.id <= s.acknowledged {
		return 0
	}
	delta := r.id - s.acknowledged
	if delta > uint64(len(s.pending)) {
		return 0
	}
	for range delta {
		id := s.pending[0].id
		if id+65536 > high {
			confirmed[id] = true
		}
		s.ack(arrival{l: s.l, id: id}, now)
	}
	s.acknowledged = r.id
	return int(delta)
}
