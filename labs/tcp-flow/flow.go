package main

import "time"

// Credit tracks delivered frames per 50 ms, with room for a 25% increase.
// A lane with no recent progress must drain before accepting another burst.
type controller struct {
	fair              bool
	credit, delivered []int
	epoch             time.Time
	tokens            float64
}

func newController(n int, t time.Time) *controller {
	c := &controller{false, make([]int, n), make([]int, n), t, 0}
	for i := range c.credit {
		c.credit[i] = 32
	}
	return c
}
func (c *controller) advance(now time.Time) {
	d := now.Sub(c.epoch)
	if d < 50*ms {
		return
	}
	for i, v := range c.delivered {
		estimate := int(float64(v) * float64(50*ms) / float64(d))
		c.credit[i] = max(16, min(800, max(c.credit[i]*9/10, min(c.credit[i]*3/2, estimate*5/4+8))))
		c.delivered[i] = 0
	}
	c.epoch = now
}
func (c *controller) pick(qs [][]frame, exclude int, now time.Time) int {
	best, score := -1, 1<<30
	for i, q := range qs {
		if i == exclude || len(q) >= c.credit[i] || len(q) > 0 && now.Sub(q[0].at) > 55*ms {
			continue
		}
		s := len(q) * 10000 / c.credit[i]
		if c.fair {
			s = len(q)
		}
		if s < score {
			best, score = i, s
		}
	}
	return best
}
