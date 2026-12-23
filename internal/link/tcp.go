package link

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"time"
)

const Lanes = 6
const TCPMode = "xhttp6-v2"
const LaneAck byte = 12

// REALITY terminates at Xray. Bind the forwarded stream to the control
// session using its TLS exporter, both nonces and distinct role labels.
func LaneProof(key, header, challenge []byte, server bool) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(TCPMode))
	if server {
		m.Write([]byte{1})
	} else {
		m.Write([]byte{0})
	}
	m.Write(header)
	m.Write(challenge)
	return m.Sum(nil)
}

type LaneDial func(context.Context, byte) (net.Conn, error)

func DialLane(ctx context.Context, via LaneDial, key, id []byte, slot byte, gen uint64) (net.Conn, error) {
	t, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	c, e := via(t, slot)
	if e != nil {
		return nil, e
	}
	stop := context.AfterFunc(t, func() { c.Close() })
	header := binary.BigEndian.AppendUint64(append(append([]byte{}, id...), slot), gen)
	nonce := make([]byte, Size)
	if _, e = rand.Read(nonce); e == nil {
		header = append(header, nonce...)
		e = Write(c, Bind, header)
	}
	var k byte
	var challenge, reply []byte
	if e == nil {
		k, challenge, e = Read(c)
		if e == nil && (k != Bind || len(challenge) != Size) {
			e = errors.New("invalid lane challenge")
		}
	}
	if e == nil {
		e = Write(c, Confirm, LaneProof(key, header, challenge, false))
	}
	if e == nil {
		k, reply, e = Read(c)
		if e == nil && (k != Ready || !hmac.Equal(reply, LaneProof(key, header, challenge, true))) {
			e = errors.New("lane denied")
		}
	}
	if !stop() || e != nil {
		c.Close()
		if e == nil {
			e = t.Err()
		}
		return nil, e
	}
	return c, nil
}

type ackSlot struct{ gen, count uint64 }
type incoming struct {
	slot int
	gen  uint64
	data []byte
}
type TCPReceiver struct {
	Dial    LaneDial
	Active  func(int)
	Deliver func([]byte)
	Pong    func([]byte)
	Send    func(byte, []byte) error
}

// Run owns the six readers, bounded reorder buffer and feedback timer.
func (r TCPReceiver) Run(ctx context.Context, key, id []byte) {
	ctx, cancel := context.WithCancel(ctx)
	var readers sync.WaitGroup
	defer readers.Wait()
	defer cancel()
	events := make(chan incoming, 512)
	for i := 0; i < Lanes; i++ {
		readers.Add(1)
		go func(slot int) {
			defer readers.Done()
			send := func(v incoming) bool {
				select {
				case events <- v:
					return true
				case <-ctx.Done():
					return false
				}
			}
			for gen := uint64(1); ctx.Err() == nil; gen++ {
				c, e := DialLane(ctx, r.Dial, key, id, byte(slot), gen)
				if e == nil {
					stop := context.AfterFunc(ctx, func() { c.Close() })
					if send(incoming{slot, gen, nil}) {
						for {
							c.SetReadDeadline(time.Now().Add(16 * time.Second))
							k, b, e := Read(c)
							if e != nil {
								break
							}
							if k == Ping {
								if len(b) == 16 {
									r.Pong(b)
								} else if len(b) != 0 {
									break
								}
								continue
							}
							if k != Payload || len(b) < 40 || !send(incoming{slot, gen, b}) {
								break
							}
						}
					}
					stop()
					c.Close()
					if !send(incoming{slot, 0, nil}) {
						return
					}
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(500 * time.Millisecond):
				}
			}
		}(i)
	}
	var slots [Lanes]ackSlot
	var dirty bool
	var active int
	q := orderQueue{next: 1, waiting: make(map[uint64][]byte), emit: r.Deliver}
	var timer <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case v := <-events:
			s := &slots[v.slot]
			if v.data == nil {
				if v.gen == 0 {
					active--
				} else {
					active++
				}
				*s = ackSlot{gen: v.gen}
				r.Active(active)
				continue
			}
			s.count++
			dirty = true
			if !q.push(binary.BigEndian.Uint64(v.data), v.data[8:], time.Now()) {
				return
			}
			if timer == nil {
				timer = time.After(5 * time.Millisecond)
			}
		case now := <-timer:
			timer = nil
			q.flush(now)
			if len(q.waiting) > 0 {
				timer = time.After(5 * time.Millisecond)
			}
			if !dirty {
				continue
			}
			dirty = false
			ack := make([]byte, 0, 16*Lanes)
			for _, s := range slots {
				ack = binary.BigEndian.AppendUint64(ack, s.gen)
				ack = binary.BigEndian.AppendUint64(ack, s.count)
			}
			if r.Send(LaneAck, ack) != nil {
				return
			}
		}
	}
}

type orderQueue struct {
	next, high uint64
	waiting    map[uint64][]byte
	since      time.Time
	skipped    [2048]uint64
	emit       func([]byte)
}

func (q *orderQueue) push(id uint64, b []byte, now time.Time) bool {
	if id < q.next {
		// A bounded wait must not turn a delayed TCP frame into a permanent
		// erasure. Only a specifically skipped sequence may arrive late.
		if id > 0 && q.next-id <= 2048 && q.skipped[id%2048] == id {
			q.skipped[id%2048] = 0
			q.emit(b)
		}
		return true
	}
	if id-q.next > 8192 {
		return false
	}
	if _, ok := q.waiting[id]; ok {
		return true
	}
	if len(b) <= 192 {
		q.emit(b)
		b = nil
	}
	q.waiting[id] = b
	if id > q.high {
		q.high = id
	}
	q.flush(now)
	return true
}
func (q *orderQueue) flush(now time.Time) {
	expired := !q.since.IsZero() && now.Sub(q.since) >= 75*time.Millisecond
	for q.next <= q.high {
		b, ok := q.waiting[q.next]
		if !ok && !expired && q.high-q.next < 2048 {
			if q.since.IsZero() {
				q.since = now
			}
			return
		}
		if !ok {
			q.skipped[q.next%2048] = q.next
		}
		if b != nil {
			q.emit(b)
		}
		delete(q.waiting, q.next)
		q.next++
	}
	q.since = time.Time{}
}
