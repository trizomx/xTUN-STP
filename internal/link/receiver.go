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
	Meter      *Meter
	interval   LossWindow
	run        uint64
	order      *reorderBuffer
	gaps       map[uint64]gap
	grace      time.Duration
	Wake       chan struct{}
	mu         sync.Mutex
	key        []byte
	codecs     codecs
	blocks     [512]*block
	state      [window]byte // 1 original, 2 FEC, 4 ARQ
	high, next uint64
	sample     Sample
	last       time.Time
}

func NewReceiver(key []byte) *Receiver { return &Receiver{key: key, codecs: codecs{}} }
func (r *Receiver) settle(until uint64) {
	for ; r.next < until; r.next++ {
		slot := r.next % window
		r.sample.Total++
		r.recordLoss(1, r.state[slot]&1 != 0, r.state[slot]&7 == 0)
		if r.state[slot]&1 == 0 {
			r.sample.Lost++
			if r.state[slot]&6 == 0 {
				r.sample.Residual++
			}
		}
		delete(r.gaps, r.next)
		r.state[slot] = 0
	}
}
func (r *Receiver) Report(now time.Time) Sample {
	r.mu.Lock()
	defer r.mu.Unlock()
	cut := r.next
	if now.Sub(r.last) > 300*time.Millisecond {
		cut = r.high
	} else if r.high > 128 {
		cut = r.high - 128
	}
	for n, g := range r.gaps {
		if n < cut && now.Sub(g.since) < repairAge {
			cut = n
		}
	}
	r.settle(cut)
	r.sample.ARQ = r.gaps != nil
	s := r.sample
	r.sample = Sample{K: s.K, M: s.M}
	return s
}
func validBody(b []byte) bool {
	return len(b) >= 34 && int(be.Uint16(b))+2 <= len(b) && b[2] >= 1 && b[2] <= 4
}

// Accept returns only first deliveries, independent of ordering and parity arrival.
func (r *Receiver) Accept(p []byte, now time.Time) [][]byte {
	if len(p) < header+tag+34 || len(p) > Max || string(p[:4]) != "XT4D" {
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
	retry := p[15] == 2
	if retry && r.gaps == nil {
		return nil
	}
	if p[15] > 2 || k < 1 || k > 16 || m > 4 || m > k || base > 1<<60 {
		return nil
	}
	if parity && (idx >= m || k < 2 || len(b) > maxShard) {
		return nil
	}
	if !parity && (idx >= k || !validBody(b) || int(be.Uint16(b))+2 != len(b) || m > 0 && len(b) > maxShard) {
		return nil
	}
	r.Meter.Frame(p, false)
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
	r.advance(top, now)
	defer r.wake()
	var out [][]byte
	if !parity {
		slot := seq % window
		if retry {
			if r.state[slot] != 0 {
				return nil
			}
			if _, pending := r.gaps[seq]; !pending {
				return nil
			}
			r.state[slot] = 4
			r.sample.Retransmitted++
			r.sample.RetryBytes += uint64(len(p))
			out = r.deliver(out, seq, bytes.Clone(b[2:]), now)
		} else {
			if r.state[slot]&1 != 0 {
				return nil
			}
			if seq+1 < r.high {
				r.sample.Reordered++
			}
			if r.state[slot] == 0 {
				out = r.deliver(out, seq, bytes.Clone(b[2:]), now)
			}
			r.state[slot] |= 1
			r.sample.DataBytes += uint64(len(p))
			r.sample.K, r.sample.M = k, m
		}
		delete(r.gaps, seq)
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
		delete(r.gaps, n)
		r.state[n%window] = 2
		r.sample.Recovered++
		if retry {
			r.sample.Hybrid++
		}
		out = r.deliver(out, n, d[2:2+int(be.Uint16(d))], now)
	}
	return out
}
