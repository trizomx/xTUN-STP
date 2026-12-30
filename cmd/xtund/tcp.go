package main

import (
	"crypto/hmac"
	"log"

	"encoding/binary"
	"net"
	"sync"
	"time"

	"github.com/trizomx/xtun/internal/link"
)

var sessions sync.Map

// xHTTP lane window; overridden by -tcp-pending and -tcp-age.
var (
	tcpPending = 512
	tcpAgeMs   = 200
)

type lane struct {
	proof      []byte
	slot       int
	gen, acked uint64
	c          net.Conn
	out        chan frame
	pending    []frame
}
type frame struct {
	kind     byte
	data     []byte
	sent     time.Time
	repaired bool
}
type pool struct {
	key          []byte
	join, failed chan *lane
	done         chan struct{}
}

func acceptLanes(l net.Listener, limit int) {
	gate := make(chan struct{}, limit)
	for {
		c, e := l.Accept()
		if e != nil {
			return
		}
		select {
		case gate <- struct{}{}:
			go func() { defer func() { <-gate }(); attach(c) }()
		default:
			c.Close()
		}
	}
}
func attach(c net.Conn) {
	keep := false
	defer func() {
		if !keep {
			c.Close()
		}
	}()
	c.SetDeadline(time.Now().Add(6 * time.Second))
	k, b, e := link.Read(c)
	const n = link.Size + 9
	if e != nil || k != link.Bind || len(b) != n+32 || b[link.Size] >= link.Lanes {
		return
	}
	v, ok := sessions.Load(string(b[:link.Size]))
	if !ok {
		return
	}
	p := v.(*pool)
	challenge := random()
	if link.Write(c, link.Bind, challenge) != nil {
		return
	}
	k, mac, e := link.Read(c)
	if e != nil || k != link.Confirm || !hmac.Equal(mac, link.LaneProof(p.key, b, challenge, false)) {
		return
	}
	x := &lane{proof: link.LaneProof(p.key, b, challenge, true), slot: int(b[link.Size]), gen: binary.BigEndian.Uint64(b[link.Size+1 : n]), c: c, out: make(chan frame, 160)}
	select {
	case p.join <- x:
		keep = true
	case <-p.done:
	case <-time.After(time.Second):
	}
}
func (p *pool) writer(x *lane) {
	defer func() {
		select {
		case p.failed <- x:
		case <-p.done:
		}
	}()
	if link.Write(x.c, link.Ready, x.proof) != nil {
		return
	}
	for f := range x.out {
		x.c.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if link.Write(x.c, f.kind, f.data) != nil {
			return
		}
	}
}
func serveTCP(c net.Conn, key []byte) {
	id := random()
	p := &pool{key: key, join: make(chan *lane), failed: make(chan *lane), done: make(chan struct{})}
	sessions.Store(string(id), p)
	defer sessions.Delete(string(id))
	defer close(p.done)
	if link.Write(c, link.Session, id) != nil {
		return
	}
	wg, e := openBackend()
	if e != nil {
		log.Print("XHTTP6 backend unavailable: ", e)
		return
	}
	defer wg.Close()
	var lanes [link.Lanes]*lane
	var generations [link.Lanes]uint64
	var backlog []frame
	drop := func(x *lane) {
		if x == nil || lanes[x.slot] != x {
			return
		}
		lanes[x.slot] = nil
		close(x.out)
		x.c.Close()
		for _, f := range x.pending {
			if !f.repaired && len(backlog) < max(2048, link.Lanes*tcpPending+1) {
				backlog = append(backlog, f)
			}
		}
	}
	defer func() {
		for _, x := range lanes {
			drop(x)
		}
	}()
	ready := false
	add := func(x *lane) {
		if x.gen <= generations[x.slot] {
			x.c.Close()
			return
		}
		generations[x.slot] = x.gen
		drop(lanes[x.slot])
		lanes[x.slot] = x
		go p.writer(x)
	}
	timeout := time.NewTimer(9 * time.Second)
	defer timeout.Stop()
	select {
	case x := <-p.join:
		add(x)
	case <-timeout.C:
		return
	}
	if link.Write(c, link.Ready, nil) != nil {
		return
	}
	c.SetDeadline(time.Time{})
	controls := make(chan frame, 32)
	go func() {
		defer close(controls)
		for {
			c.SetReadDeadline(time.Now().Add(50 * time.Second))
			k, b, e := link.Read(c)
			if e != nil {
				return
			}
			if k == link.Payload {
				if len(b) < 32 || b[0] < 1 || b[0] > 4 {
					return
				}
				if _, e := wg.Write(b); e != nil {
					return
				}
				continue
			}
			if !(k == link.LaneAck && len(b) == 16*link.Lanes || k == link.Ping && len(b) == 16) {
				return
			}
			select {
			case controls <- frame{kind: k, data: b}:
			case <-p.done:
				return
			}
		}
	}()
	data := make(chan frame, 256)
	go func() {
		defer close(data)
		buf := make([]byte, link.Max)
		for seq := uint64(1); ; seq++ {
			n, e := wg.Read(buf)
			if e != nil || n < 32 || n > link.Max-8 {
				return
			}
			b := make([]byte, n+8)
			binary.BigEndian.PutUint64(b, seq)
			copy(b[8:], buf[:n])
			select {
			case data <- frame{kind: link.Payload, data: b}:
			case <-p.done:
				return
			}
		}
	}()
	cursor := 0
	// Only the scheduler owns pending queues. ACK counts include replays.
	pick := func(now time.Time, avoid *lane) *lane {
		for i := 0; i < link.Lanes; i++ {
			x := lanes[cursor]
			cursor = (cursor + 1) % link.Lanes
			if x == nil || x == avoid || len(x.pending) >= tcpPending || len(x.out) >= cap(x.out)-2 {
				continue
			}
			if len(x.pending) > 0 && now.Sub(x.pending[0].sent) > time.Duration(tcpAgeMs)*time.Millisecond {
				continue
			}
			return x
		}
		return nil
	}
	send := func(x *lane, f frame, now time.Time) {
		f.sent = now
		x.pending = append(x.pending, f)
		x.out <- f
	}
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	beat := time.NewTicker(5 * time.Second)
	defer beat.Stop()
	var latest [link.Lanes]time.Time
	var budget int
	var emptySince time.Time
	for {
		now := time.Now()
		for len(backlog) > 0 {
			x := pick(now, nil)
			if x == nil {
				break
			}
			send(x, backlog[0], now)
			backlog[0] = frame{}
			backlog = backlog[1:]
		}
		input := (<-chan frame)(data)
		if len(backlog) > 0 {
			input = nil
		}
		select {
		case x := <-p.join:
			add(x)
			latest[x.slot] = time.Time{}
		case x := <-p.failed:
			drop(x)
		case f, ok := <-input:
			if !ok {
				return
			}
			budget = min(3200, budget+1)
			backlog = append(backlog, f)
		case f, ok := <-controls:
			if !ok {
				return
			}
			if f.kind == link.Ping {
				// A full data window should not trigger a false session timeout.
				x := pick(time.Now(), nil)
				if x == nil {
					for _, alt := range lanes {
						if alt != nil && len(alt.out) < cap(alt.out) && (x == nil || len(alt.pending) < len(x.pending)) {
							x = alt
						}
					}
				}
				if x != nil {
					x.out <- f
				}
				continue
			}
			for i, x := range lanes {
				a := f.data[i*16:]
				if x == nil || binary.BigEndian.Uint64(a) != x.gen {
					continue
				}
				count := binary.BigEndian.Uint64(a[8:])
				n := count - x.acked
				if n > uint64(len(x.pending)) {
					return
				}
				if n > 0 {
					latest[i] = x.pending[n-1].sent
					clear(x.pending[:n])
					x.pending = x.pending[n:]
					x.acked = count
				}
			}
		case <-beat.C:
			for _, x := range lanes {
				if x != nil {
					select {
					case x.out <- frame{kind: link.Ping}:
					default:
						drop(x)
					}
				}
			}
		case now := <-tick.C:
			ready = false
			for i, x := range lanes {
				if x == nil {
					continue
				}
				ready = true
				if len(x.pending) == 0 {
					continue
				}
				if now.Sub(x.pending[0].sent) > 2*time.Second {
					drop(x)
					continue
				}
				for j := range x.pending {
					f := &x.pending[j]
					if budget < 25 || now.Sub(f.sent) < 55*time.Millisecond {
						break
					}
					if f.repaired {
						continue
					}
					ahead := 0
					for k, t := range latest {
						if k != i && t.Sub(f.sent) >= 8*time.Millisecond {
							ahead++
						}
					}
					if ahead < 2 {
						break
					}
					y := pick(now, x)
					if y == nil {
						break
					}
					f.repaired = true
					send(y, *f, now)
					budget -= 25
				}
			}
			if ready {
				emptySince = time.Time{}
			} else if emptySince.IsZero() {
				emptySince = now
			} else if now.Sub(emptySince) > 10*time.Second {
				return
			}
		}
	}
}
