package link

import "time"

// The UDP reader owns this queue. Never wait an RTT or delay late repairs.
// A hold starts at the first gap and cannot be extended by newer packets.
type reorderBuffer struct {
	next    uint64
	pending map[uint64][]byte
	until   time.Time
	hold    time.Duration
}

func (r *Receiver) EnableOrdering() {
	r.order = &reorderBuffer{pending: make(map[uint64][]byte), hold: 2 * time.Millisecond}
}
func (r *Receiver) OrderDeadline() time.Time {
	if r.order == nil {
		return time.Time{}
	}
	return r.order.until
}
func (r *Receiver) FlushOrder(now time.Time) [][]byte {
	if r.order == nil || r.order.until.IsZero() || now.Before(r.order.until) {
		return nil
	}
	return r.order.flush(nil)
}
func (q *reorderBuffer) flush(out [][]byte) [][]byte {
	for len(q.pending) > 0 {
		var low uint64 = ^uint64(0)
		for n := range q.pending {
			if n < low {
				low = n
			}
		}
		out = append(out, q.pending[low])
		delete(q.pending, low)
		q.next = low + 1
	}
	q.until = time.Time{}
	if q.hold > time.Millisecond {
		q.hold -= time.Millisecond
	}
	return out
}
func (r *Receiver) deliver(out [][]byte, n uint64, p []byte, now time.Time) [][]byte {
	q := r.order
	if q == nil {
		return append(out, p)
	}
	if !q.until.IsZero() && !now.Before(q.until) {
		out = q.flush(out)
	}
	if n < q.next {
		return append(out, p)
	}
	if n > q.next {
		if len(q.pending) == 0 {
			q.until = now.Add(q.hold)
		}
		q.pending[n] = p
		if len(q.pending) >= 32 || n-q.next >= 64 {
			return q.flush(out)
		}
		return out
	}
	out = append(out, p)
	q.next++
	if len(q.pending) > 0 {
		for q.pending[q.next] != nil {
			out = append(out, q.pending[q.next])
			delete(q.pending, q.next)
			q.next++
		}
		if len(q.pending) == 0 {
			q.until = time.Time{}
			if q.hold < 5*time.Millisecond {
				q.hold += time.Millisecond
			}
		}
	}
	return out
}
