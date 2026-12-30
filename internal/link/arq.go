package link

import (
	"bytes"
	"crypto/hmac"
	"errors"
	"sync"
	"time"
)

const (
	maxRequest = 32
	cacheAge   = 1200 * time.Millisecond
	repairAge  = 850 * time.Millisecond
	TailDelay  = 25 * time.Millisecond
)

// Cache stores authenticated original frames only, never parity or retries.
// The TLS reader can serve requests even while the WG socket is idle.
type cached struct {
	seq        uint64
	sent, last time.Time
	attempts   int
	wire       []byte
}
type Cache struct {
	mu     sync.Mutex
	key    []byte
	slots  [window]cached
	high   uint64
	credit int
	send   func([]byte) error
}

func NewCache(key []byte, send func([]byte) error) *Cache {
	return &Cache{key: key, send: send, credit: 4 * 1500}
}
func (c *Cache) Send(p []byte) error {
	if p[15] == 0 {
		seq := be.Uint64(p[4:]) + uint64(p[12])
		c.mu.Lock()
		c.high = seq + 1
		if len(p) <= maxShard+header+tag {
			c.slots[seq%window] = cached{seq: seq, sent: time.Now(), wire: p}
			c.credit += len(p) * 15 / 100
			if c.credit > 32*1500 {
				c.credit = 32 * 1500
			}
		}
		c.mu.Unlock()
	}
	return c.send(p)
}

// Tail announces the exclusive high-water mark, including an otherwise
// invisible last lost packet. It does not advance the data sequence.
func (c *Cache) Tail() error {
	b := make([]byte, 12, 12+tag)
	copy(b, "XT4W")
	c.mu.Lock()
	be.PutUint64(b[4:], c.high)
	c.mu.Unlock()
	return c.send(append(b, mac(c.key, b)...))
}
func (c *Cache) Resend(ids []byte, now time.Time) error {
	if len(ids) == 0 || len(ids) > 8*maxRequest || len(ids)%8 != 0 {
		return errors.New("invalid nack")
	}
	for ; len(ids) > 0; ids = ids[8:] {
		n := be.Uint64(ids)
		c.mu.Lock()
		item := &c.slots[n%window]
		if len(item.wire) == 0 || item.seq != n || item.attempts >= 2 || now.Sub(item.sent) > cacheAge || now.Sub(item.last) < 60*time.Millisecond || len(item.wire) > c.credit {
			c.mu.Unlock()
			continue
		}
		item.attempts++
		item.last = now
		c.credit -= len(item.wire)
		wire := item.wire
		c.mu.Unlock()
		data := bytes.Clone(wire[:len(wire)-tag])
		data[15] = 2
		if err := c.send(append(data, mac(c.key, data)...)); err != nil {
			return err
		}
	}
	return nil
}

type gap struct {
	since, due time.Time
	requests   int
	deferred   bool
}

func NewARQReceiver(key []byte, delay int) *Receiver {
	r := NewReceiver(key)
	r.gaps = make(map[uint64]gap)
	r.Wake = make(chan struct{}, 1)
	r.grace = time.Duration(delay+7) * time.Millisecond
	return r
}
func (r *Receiver) advance(top uint64, now time.Time) {
	if top <= r.high {
		return
	}
	if top-r.next > window {
		floor := top - window
		stop := floor
		if stop > r.high {
			stop = r.high
		}
		r.settle(stop)
		r.recordLoss(floor-r.next, false, true)
		r.sample.Total += floor - r.next
		r.sample.Lost += floor - r.next
		r.sample.Residual += floor - r.next
		r.next = floor
	}
	if r.gaps != nil {
		start := r.high
		if start < r.next {
			start = r.next
		}
		for n := start; n < top; n++ {
			r.gaps[n] = gap{since: now, due: now.Add(r.grace)}
		}
	}
	r.high = top
	r.last = now
}
func (r *Receiver) wake() {
	if len(r.gaps) > 0 {
		select {
		case r.Wake <- struct{}{}:
		default:
		}
	}
}
func (r *Receiver) Tail(p []byte, now time.Time) {
	if r.gaps == nil || len(p) != 12+tag || string(p[:4]) != "XT4W" || !hmac.Equal(p[12:], mac(r.key, p[:12])) {
		return
	}
	n := be.Uint64(p[4:])
	if n > 1<<60 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.advance(n, now)
	r.wake()
}

// Requests is polled only while gaps exist. Use a short FEC/reorder grace
// period, then at most one retry after an RTT with a scheduling allowance.
func (r *Receiver) Requests(now time.Time, rtt int64) ([]byte, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wait := time.Duration(rtt+25) * time.Millisecond
	if rtt <= 0 {
		wait = 180 * time.Millisecond
	}
	if wait < 80*time.Millisecond {
		wait = 80 * time.Millisecond
	}
	if wait > 450*time.Millisecond {
		wait = 450 * time.Millisecond
	}
	var ids []byte
	for n, g := range r.gaps {
		if now.Sub(g.since) >= repairAge {
			delete(r.gaps, n)
			continue
		}
		if g.requests >= 2 || now.Before(g.due) || len(ids) >= maxRequest*8 {
			continue
		}
		// Hybrid repair. Each authenticated RS parity shard replaces one
		// missing original in the first request round. A timeout restores
		// ordinary selective ARQ if the chosen retransmission was lost.
		if g.requests == 0 && !g.deferred && r.coveredByParity(n) {
			g.deferred = true
			g.due = now.Add(wait)
			r.gaps[n] = g
			r.sample.Deferred++
			continue
		}
		ids = be.AppendUint64(ids, n)
		g.requests++
		g.due = now.Add(wait)
		r.gaps[n] = g
		r.sample.Requests++
	}
	return ids, len(r.gaps) > 0
}

// Only a parity frame establishes the final size of a shortened block.
// Reserve the highest missing sequence numbers for RS reconstruction.
func (r *Receiver) coveredByParity(n uint64) bool {
	for offset := uint64(0); offset < 16 && offset <= n; offset++ {
		base := n - offset
		b := r.blocks[base%uint64(len(r.blocks))]
		if b == nil || b.base != base || b.complete || b.k <= int(offset) {
			continue
		}
		credit := 0
		for j := 0; j < b.m; j++ {
			if b.shards[16+j] != nil {
				credit++
			}
		}
		for j := b.k - 1; j >= int(offset); j-- {
			if b.shards[j] == nil {
				credit--
			}
		}
		return credit >= 0
	}
	return false
}
