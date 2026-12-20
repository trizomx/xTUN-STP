package link

import (
	"bytes"
	"crypto/hmac"
	"sync"
	"time"
)

const window = 4096

type block struct {
	base        uint64
	shards      [20][]byte
	seen        uint32
	k, m, width int
	complete    bool
}
type Receiver struct {
	mu         sync.Mutex
	key        []byte
	codecs     codecs
	blocks     [512]*block
	state      [window]byte // 1 original, 2 reconstructed
	high, next uint64
	sample     Sample
	last       time.Time
}

func NewReceiver(key []byte) *Receiver { return &Receiver{key: key, codecs: codecs{}} }
func (r *Receiver) settle(until uint64) {
	for ; r.next < until; r.next++ {
		slot := r.next % window
		r.sample.Total++
		if r.state[slot]&1 == 0 {
			r.sample.Lost++
			if r.state[slot]&2 == 0 {
				r.sample.Residual++
			}
		}
		r.state[slot] = 0
	}
}
func (r *Receiver) Report(now time.Time) Sample {
	r.mu.Lock()
	defer r.mu.Unlock()
	if now.Sub(r.last) > 300*time.Millisecond {
		r.settle(r.high)
	} else if r.high > 128 {
		r.settle(r.high - 128)
	}
	s := r.sample
	r.sample = Sample{K: s.K, M: s.M}
	return s
}
func validBody(b []byte) bool {
	return len(b) >= 34 && int(be.Uint16(b))+2 <= len(b) && b[2] >= 1 && b[2] <= 4
}

// Accept returns only first deliveries, independent of ordering and parity arrival.
func (r *Receiver) Accept(p []byte, now time.Time) [][]byte {
	if len(p) < header+tag+34 || len(p) > Max || string(p[:4]) != "XT3D" {
		return nil
	}
	end := len(p) - tag
	if !hmac.Equal(p[end:], mac(r.key, p[:end])) {
		return nil
	}
	base := be.Uint64(p[4:])
	idx, k, m := int(p[12]), int(p[13]), int(p[14])
	parity := p[15] == 1
	b := p[header:end]
	if p[15] > 1 || k < 1 || k > 16 || m > 4 || m > k || base > 1<<60 {
		return nil
	}
	if parity && (idx >= m || k < 2 || len(b) > maxShard) {
		return nil
	}
	if !parity && (idx >= k || !validBody(b) || int(be.Uint16(b))+2 != len(b) || m > 0 && len(b) > maxShard) {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	seq := base + uint64(idx)
	top := seq + 1
	if parity {
		top = base + uint64(k)
	}
	if top <= r.next {
		return nil
	}
	if top > r.high {
		if top-r.next > window {
			// Account for wholly missing groups without iterating over a long outage.
			floor := top - window
			stop := floor
			if stop > r.high {
				stop = r.high
			}
			r.settle(stop)
			r.sample.Total += floor - r.next
			r.sample.Lost += floor - r.next
			r.sample.Residual += floor - r.next
			r.next = floor
		}
		r.high = top
	}
	var out [][]byte
	if !parity {
		slot := seq % window
		if r.state[slot]&1 != 0 {
			return nil
		}
		if seq+1 < r.high {
			r.sample.Reordered++
		}
		if r.state[slot] == 0 {
			out = append(out, bytes.Clone(b[2:]))
		}
		r.state[slot] |= 1
		r.sample.DataBytes += uint64(len(p))
		r.sample.K, r.sample.M = k, m
		r.last = now
		if m == 0 {
			return out
		}
	}
	slot := base % uint64(len(r.blocks))
	g := r.blocks[slot]
	if g != nil && g.base > base {
		return out
	}
	if g == nil || g.base != base {
		g = &block{base: base}
		r.blocks[slot] = g
	}
	pos := idx
	if parity {
		pos = 16 + idx
	}
	if g.seen&(1<<pos) != 0 {
		return out
	}
	g.seen |= 1 << pos
	if parity {
		r.sample.ParityBytes += uint64(len(p))
	}
	if g.complete {
		return out
	}
	if parity {
		if g.k != 0 && (g.k != k || g.m != m || g.width != len(b)) {
			return out
		}
		g.k, g.m, g.width = k, m, len(b)
	}
	g.shards[pos] = bytes.Clone(b)
	if g.k == 0 {
		if g.seen == (1<<k)-1 {
			g.complete = true
			g.shards = [20][]byte{}
		}
		return out
	}
	k, m = g.k, g.m
	count := 0
	for i := 0; i < k; i++ {
		if g.shards[i] != nil {
			count++
		}
	}
	for i := 0; i < m; i++ {
		if g.shards[16+i] != nil {
			count++
		}
	}
	if count < k {
		return out
	}
	g.complete = true
	defer func() { g.shards = [20][]byte{} }()
	if g.seen&((1<<k)-1) == (1<<k)-1 {
		return out
	}
	shards := make([][]byte, k+m)
	for i := 0; i < k; i++ {
		if part := g.shards[i]; part != nil {
			if len(part) > g.width {
				return out
			}
			shards[i] = make([]byte, g.width)
			copy(shards[i], part)
		}
	}
	copy(shards[k:], g.shards[16:16+m])
	if r.codecs.get(k, m).ReconstructData(shards) != nil {
		return out
	}
	for i, d := range shards[:k] {
		n := base + uint64(i)
		if n < r.next || r.state[n%window] != 0 || !validBody(d) {
			continue
		}
		r.state[n%window] = 2
		r.sample.Recovered++
		out = append(out, d[2:2+int(be.Uint16(d))])
	}
	return out
}
