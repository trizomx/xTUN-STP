package main

import "time"

// Applied after duplicate suppression. Small responses bypass gaps but
// leave a marker so the data cursor never waits for them again.
type reorder struct {
	skipped, maxGap int
	hold            bool
	next, high      uint64
	waiting         map[uint64][]byte
	since           time.Time
	emit            func([]byte)
}

func newReorder(emit func([]byte)) *reorder {
	return &reorder{next: 1, waiting: make(map[uint64][]byte), emit: emit}
}
func (q *reorder) push(id uint64, b []byte) {
	if id < q.next {
		q.emit(b)
		return
	}
	if len(b) <= 192 {
		q.emit(b)
		b = nil
	}
	q.waiting[id] = b
	q.high = max(id, q.high)
}
func (q *reorder) flush(now time.Time) {
	limit := 75 * ms
	if q.hold {
		limit = 180 * ms
	}
	expired := !q.since.IsZero() && now.Sub(q.since) >= limit
	for q.next <= q.high {
		b, ok := q.waiting[q.next]
		if !ok && !expired && q.high-q.next < 2048 {
			if q.since.IsZero() {
				q.since = now
			}
			return
		}
		if !ok {
			q.skipped++
		}
		if b != nil {
			q.emit(b)
		}
		delete(q.waiting, q.next)
		q.next++
	}
	if !q.since.IsZero() {
		q.maxGap = max(q.maxGap, int(now.Sub(q.since)/ms))
	}
	q.since = time.Time{}
}
