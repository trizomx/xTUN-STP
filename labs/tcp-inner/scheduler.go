package main

import (
	"golang.zx2c4.com/wireguard/tun"
	"sync/atomic"
	"time"
)

type stats struct {
	trace
	skipped, maxGap, stalls                            int
	originals, copies, forced, drops, failed, rejoined int
	longest, lo, hi, queue                             int
	depths                                             histogram
}
type relay struct {
	up                                  *uplink
	g                                   group
	p                                   *pool
	tuned, dynamic, burst, repair, hold bool
	stats
}

func (r *relay) run(src, dst tun.Device, crash string, stop *atomic.Bool, done chan stats) {
	q := make(chan packet, 4096)
	var overflow atomic.Int64
	go func() {
		for {
			b := grab(src)
			select {
			case q <- packet{time.Now(), b}:
			default:
				overflow.Add(1)
			}
		}
	}()
	order := newReorder(func(b []byte) { inject(dst, b) })
	order.hold = r.hold
	var lastDrop time.Time
	var fb []arrival
	var bulk, small []packet
	var rescue []frame
	seen := map[uint64]bool{}
	confirmed := map[uint64]bool{}
	replay := map[uint64]bool{}
	var high, id uint64
	tokens := 0.
	capTokens, earn := 96., .02
	if r.repair {
		capTokens, earn = 512, .04
	}
	if r.burst {
		capTokens, earn = 512, .04
	}

	tick := time.NewTicker(ms)
	defer tick.Stop()
	epoch := time.Now()
	base := epoch
	r.lo = 999
	faults := 0
	for range tick.C {
		now := time.Now()
		if stop.Load() {
			r.drops += int(overflow.Load())
			r.skipped = order.skipped
			r.maxGap = order.maxGap
			done <- r.stats
			return
		}
		if t := origin.Load(); t != nil && crash != "" && faults < 2 && now.Sub(*t) >= time.Duration(5000+faults*2500)*ms {
			count := 2
			if crash == "all" {
				count = lanes
			}
			for j := 0; j < count; j++ {
				if l := r.g[(faults*2+j)%lanes].l; l != nil {
					disconnect(l.client)
				}
			}
			faults++
		}
		for n := len(r.p.failed); n > 0; n-- {
			l := <-r.p.failed
			s := &r.g[l.idx]
			if s.l == l {
				r.failed++
				rescue = append(rescue, s.detach(l, now)...)
			}
		}
		for n := len(r.p.ready); n > 0; n-- {
			l := <-r.p.ready
			s := &r.g[l.idx]
			if s.l != nil {
				panic("duplicate lane")
			}
			if !s.down.IsZero() {
				r.rejoined++
				r.longest = max(r.longest, int(now.Sub(s.down)/ms))
			}
			s.attach(l)
		}
		for n := len(r.p.arrivals); n > 0; n-- {
			a := <-r.p.arrivals
			if r.g[a.l.idx].l != a.l {
				continue
			}
			if r.up == nil {
				fb = append(fb, a)
			} else {
				r.up.send <- arrival{l: a.l, id: a.id}
			}
			if seen[a.id] || high >= a.id+65536 {
				continue
			}
			seen[a.id] = true
			if a.id > high {
				for k := high + 1; k <= a.id; k++ {
					if k > 65536 {
						delete(seen, k-65536)
					}
				}
				high = a.id
			}
			if r.tuned {
				order.push(a.id, a.b)
			} else {
				inject(dst, a.b)
			}
		}
		if r.tuned {
			order.flush(now)
		}
		// A real uplink also carries feedback. Ignore stale generations on reconnect.
		if r.up != nil {
			for n := len(r.up.feedback); n > 0; n-- {
				receipt := <-r.up.feedback
				if receipt.idx >= lanes {
					panic("bad receipt")
				}
				s := &r.g[receipt.idx]
				if s.l == nil || s.l.gen != receipt.gen {
					continue
				}
				if r.up.compact {
					tokens = min(capTokens, tokens+float64(s.cumulative(receipt, now, confirmed, id))*earn)
					continue
				}
				if receipt.id+65536 > id {
					confirmed[receipt.id] = true
				}
				s.ack(arrival{l: s.l, id: receipt.id}, now)
				tokens = min(capTokens, tokens+earn)
			}
		}
		// Plaintext control only: simulated 5 ms feedback batches.
		for len(fb) > 0 && now.Sub(fb[0].at) >= 20*ms+5*ms-fb[0].at.Sub(base)%(5*ms) {
			a := fb[0]
			fb = fb[1:]
			if a.id+65536 > id {
				confirmed[a.id] = true
			}
			r.g[a.l.idx].ack(a, now)
			tokens = min(capTokens, tokens+earn)
		}
		if now.Sub(epoch) >= 50*ms {
			for i := range r.g {
				s := &r.g[i]
				if s.l != nil {
					s.refresh(now.Sub(epoch))
				}
			}
			epoch = now
		}
		for n := len(q); n > 0; n-- {
			p := <-q
			if r.up == nil {
				r.sample(p.b)
			}
			if len(bulk)+len(small) >= 4096 {
				r.drops++
				continue
			}
			if r.tuned && len(p.b) <= 192 {
				small = append(small, p)
			} else {
				bulk = append(bulk, p)
			}
		}
		// Drop stale bulk before handing it to outer TCP. Inner TCP supplies recovery.
		if r.tuned {
			if len(bulk) > 0 && now.Sub(bulk[0].at) > 40*ms && now.Sub(lastDrop) > 100*ms && crash == "" {
				lastDrop = now
				r.drops++
				bulk = bulk[1:]
			}
		}
		r.queue = max(r.queue, len(bulk)+len(small))
		send := func(p packet, s *slot) {
			id++
			if id > 65536 {
				delete(confirmed, id-65536)
				delete(replay, id-65536)
			}
			s.send(frame{id: id, b: p.b}, now)
			r.originals++
			if t := origin.Load(); t != nil && now.Sub(*t) >= 4*time.Second && now.Sub(*t) < windowEnd {
				r.depths.add(now.Sub(p.at))
			}
		}
		for count := 0; len(small) > 0 && count < 32; count++ {
			s := r.g.pick(now, -1)
			if s == nil {
				break
			}
			send(small[0], s)
			small = small[1:]
		}
		for len(rescue) > 0 {
			f := rescue[0]
			if confirmed[f.id] {
				rescue = rescue[1:]
				continue
			}
			s := r.g.pick(now, -1)
			if s == nil {
				break
			}
			rescue = rescue[1:]
			f.copy = true
			s.send(f, now)
			replay[f.id] = true
			r.forced++
		}
		for i := range r.g {
			s := &r.g[i]
			if s.l == nil || len(s.pending) == 0 {
				continue
			}
			age := now.Sub(s.pending[0].sent)
			if age > 1500*ms {
				disconnect(s.l.client)
				continue
			}
			threshold := 65 * ms
			if r.dynamic {
				threshold = s.est.timeout()
			}
			if r.repair {
				threshold = 52 * ms
			}
			r.lo = min(r.lo, int(threshold/ms))
			r.hi = max(r.hi, int(threshold/ms))
			if age >= 65*ms && !s.blocked {
				r.stalls++
				s.blocked = true
			}
			if r.repair {
				// When independent lanes report newer data, freeze that lane and rescue its queued frames.
				if age >= 52*ms && ahead(&r.g, i, s.pending[0].sent) {
					s.frozen = true
				}
				if !s.frozen {
					continue
				}
				for _, f := range s.pending {
					if tokens < 1 {
						break
					}
					if f.copy || confirmed[f.id] || replay[f.id] {
						continue
					}
					alt := r.g.pick(now, i)
					if alt == nil {
						break
					}
					f.copy = true
					alt.send(f, now)
					tokens--
					r.copies++
					replay[f.id] = true
				}
				continue
			}
			if age < threshold || tokens < 1 {
				continue
			}
			// After a confirmed stall the rest of this TCP stream is also blocked.
			// Use the oldest sequence as evidence, and keep all rescue traffic budgeted.
			for _, f := range s.pending {
				if tokens < 1 || (!r.burst && now.Sub(f.sent) < 45*ms) {
					break
				}
				if f.copy || confirmed[f.id] || replay[f.id] {
					continue
				}
				alt := r.g.pick(now, i)
				reference := f.sent
				if r.burst {
					reference = s.pending[0].sent
				}
				if alt == nil || alt.progress.Sub(reference) < 5*ms {
					break
				}
				f.copy = true
				alt.send(f, now)
				tokens--
				r.copies++
				replay[f.id] = true
			}
		}
		for len(bulk) > 0 {
			s := r.g.pick(now, -1)
			if s == nil {
				break
			}
			send(bulk[0], s)
			bulk = bulk[1:]
		}
	}
}
