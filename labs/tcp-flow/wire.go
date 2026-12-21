package main

import (
	"encoding/binary"
	"fmt"
	"golang.zx2c4.com/wireguard/replay"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net"
	"net/netip"
	"os"
	"sort"
	"strconv"
	"time"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}

type pkt struct {
	at time.Time
	b  []byte
}

var start time.Time

const ms = time.Millisecond

func wire(a, b tun.Device, delay int, down bool, loss string) {
	q := make(chan pkt, 32000)
	go func() {
		for p := range q {
			if d := time.Until(p.at); d > 0 {
				time.Sleep(d)
			}
			_, e := b.Write([][]byte{p.b}, 0)
			must(e)
		}
	}()
	var next time.Time
	drops := map[int]int{}
	for {
		buf := make([]byte, 1600)
		lens := []int{0}
		_, e := a.Read([][]byte{buf}, lens, 0)
		must(e)
		n := lens[0]
		buf = buf[:n]
		now := time.Now()
		if n < 60 || buf[6] != 6 {
			panic("unexpected packet")
		}
		if next.Before(now) {
			next = now
		}
		if down {
			next = next.Add(time.Duration(n * 40)) // shared 200 Mbps
			port := int(binary.BigEndian.Uint16(buf[40:]))
			if n > 500 {
				elapsed := int(now.Sub(start) / ms)
				if elapsed < 9000 && elapsed >= 4500 && (loss == "all" || loss == "one" && port == 9000) && drops[port] < 1+(elapsed-4500)/1000 {
					drops[port]++
					fmt.Fprintln(os.Stderr, "drop", port, elapsed)
					continue
				}
			}
		}
		q <- pkt{next.Add(time.Duration(delay) * ms), buf}
	}
}

const size = 1200

type frame struct {
	id int
	at time.Time
}
type event struct {
	id, lane int
	at       time.Time
}

func main() {
	if len(os.Args) != 5 {
		panic("arguments: ack_ms loss mode rate_mbps")
	}
	ack, _ := strconv.Atoi(os.Args[1])
	loss := os.Args[2]
	mode := os.Args[3]
	rate, _ := strconv.Atoi(os.Args[4])
	a := netip.MustParseAddr("fd00::1")
	b := netip.MustParseAddr("fd00::2")
	ta, na, e := netstack.CreateNetTUN([]netip.Addr{a}, nil, 1500)
	must(e)
	tb, nb, e := netstack.CreateNetTUN([]netip.Addr{b}, nil, 1500)
	must(e)
	go wire(ta, tb, 20, true, loss)
	go wire(tb, ta, ack, false, loss)
	n := map[string]int{"fair2": 2, "fair3": 3, "fair5": 5, "fair6": 6, "fair4": 4, "flow3": 3, "flow4": 4, "flow5": 5, "flow6": 6, "six": 6, "four": 4, "plain": 3, "balance": 3, "single": 1, "pair": 2, "spare": 3, "adaptive": 3, "triple": 3, "standby": 2}[mode]
	if n == 0 || rate < 1 || rate > 180 || (ack != 150 && ack != 20) || (loss != "none" && loss != "one" && loss != "all") {
		panic("invalid experiment arguments")
	}
	weighted := mode == "balance" || mode == "plain" || mode == "four" || mode == "six"
	out := make([]chan int, n)
	rx := make(chan event, 100000)
	var handshake int64
	for i := 0; i < n; i++ {
		addr := netip.AddrPortFrom(a, uint16(9000+i))
		l, e := na.ListenTCPAddrPort(addr)
		must(e)
		t := time.Now()
		c, e := nb.DialTCPAddrPort(addr)
		must(e)
		handshake = time.Since(t).Milliseconds()
		s, e := l.Accept()
		must(e)
		out[i] = make(chan int, 32000)
		go func(w net.Conn) {
			p := make([]byte, size)
			for id := range out[i] {
				binary.BigEndian.PutUint64(p, uint64(id))
				k, e := w.Write(p)
				must(e)
				if k != size {
					panic(k)
				}
			}
		}(s)
		go func() {
			p := make([]byte, size)
			for {
				_, e := io.ReadFull(c, p)
				must(e)
				rx <- event{int(binary.BigEndian.Uint64(p)), i, time.Now()}
			}
		}()
	}
	fair := mode[:min(len(mode), 4)] == "fair"
	flow := fair || mode[:min(len(mode), 4)] == "flow"
	// Construct demand independently of actual scheduler wakeups.
	due := []time.Duration{0}
	for t := 0; t < 9000; t += 200 {
		r := min(rate, 1<<min(t/200, 10))
		for k := 1; k <= 200*r*1000/(8*size); k++ {
			due = append(due, time.Duration(t)*ms+time.Duration(k*8*size*1000/r))
		}
	}
	start = time.Now()
	ctl := newController(n, start)
	ctl.fair = fair
	var wg replay.Filter
	rejected, behind := 0, 0

	var wait []float64
	maxDepth, oldest := 0, 0

	tick := time.NewTicker(ms)
	pending := make([][]frame, n)
	feedback := []event{}
	progress := make([]time.Time, n)
	born := make([]time.Time, 190000)
	seen := make([]bool, len(born))
	confirmed := make([]bool, len(born))
	replayed := make([]bool, len(born))
	until := make([]time.Time, n)
	var lat []float64
	sent, received, copies, late, high, good, probes := 0, 0, 0, 0, 0, 0, 0
	send := func(i, id int, now time.Time) { out[i] <- id; pending[i] = append(pending[i], frame{id, now}) }
	active := n
	if mode == "standby" || mode == "spare" || mode == "adaptive" {
		active--
	}
	// Select the shortest outstanding queue among lanes still making progress.
	choose := func(exclude int, now time.Time) int {
		best, cost := -1, 1<<30
		for k, q := range pending {
			if k == exclude {
				continue
			}
			score := len(q)
			if len(q) > 0 && now.Sub(q[0].at) > 60*ms {
				score += 100000
			}
			if score < cost {
				best, cost = k, score
			}
		}
		return best
	}
	for range tick.C {
		now := time.Now()
		elapsed := now.Sub(start)
		slot := int(elapsed / ms)
		for count := len(rx); count > 0; count-- {
			r := <-rx
			feedback = append(feedback, r)
			if r.id == 0 || seen[r.id] {
				continue
			}
			if !wg.ValidateCounter(uint64(r.id), ^uint64(0)) {
				rejected++
			}
			behind = max(behind, high-r.id)
			seen[r.id] = true
			received++
			if r.at.Sub(start) >= 4*time.Second && r.at.Sub(start) < 9*time.Second {
				good++
			}
			if born[r.id].Sub(start) >= 4*time.Second {
				lat = append(lat, float64(r.at.Sub(born[r.id]))/1e6)
				if r.id < high {
					late++
				}
			}
			if r.id > high {
				high = r.id
			}
		}
		// Ideal application feedback batched every 5 ms with 20 ms uplink.
		for len(feedback) > 0 && feedback[0].at.Sub(start) <= time.Duration(slot/5*5-20)*ms {
			r := feedback[0]
			feedback = feedback[1:]
			confirmed[r.id] = true
			q := pending[r.lane]
			for len(q) > 0 {
				f := q[0]
				q = q[1:]
				progress[r.lane] = f.at
				if f.id == r.id {
					break
				}
			}
			pending[r.lane] = q
			ctl.delivered[r.lane]++
			ctl.tokens = min(96, ctl.tokens+0.02)
		}
		ctl.advance(now)
		if received == len(due)-1 || elapsed >= 13*time.Second {
			break
		}
		if n > active && slot/20 > probes && slot < 9000 {
			probes = slot / 20
			send(n-1, 0, now)
		}
		if flow {
			for i, q := range pending {
				if len(q) == 0 || now.Sub(q[0].at) < 65*ms {
					continue
				}
				for _, f := range q {
					if ctl.tokens < 1 || now.Sub(f.at) < 45*ms {
						break
					}
					if replayed[f.id] || confirmed[f.id] {
						continue
					}
					j := ctl.pick(pending, i, now)
					if j < 0 || progress[j].Sub(f.at) < 5*ms {
						break
					}
					send(j, f.id, now)
					copies++
					replayed[f.id] = true
					ctl.tokens--
				}
			}
		} else if n > 1 && mode != "plain" {
			for i := 0; i < active; i++ {
				q := pending[i]
				if len(q) == 0 || now.Sub(q[0].at) < 65*ms {
					continue
				}
				j := n - 1
				if n == active {
					j = (i + 1) % n
				}
				if weighted {
					j = choose(i, now)
					if len(pending[j]) > 0 && now.Sub(pending[j][0].at) > 55*ms {
						continue
					}
				}
				if progress[j].Sub(q[0].at) < 10*ms {
					continue
				}
				if mode == "adaptive" || mode == "standby" {
					until[i] = now.Add(180 * ms)
				}
				for _, f := range q {
					if now.Sub(f.at) < 45*ms {
						break
					}
					if f.id != 0 && !confirmed[f.id] && !replayed[f.id] && now.Sub(f.at) < 200*ms {
						if weighted {
							j = choose(i, now)
							if len(pending[j]) > rate*1000*65/(8*size*2) {
								break
							}
						}
						send(j, f.id, now)
						replayed[f.id] = true
						copies++
					}
				}
			}
		}
		for sent+1 < len(due) && due[sent+1] <= elapsed {
			i := (sent + 1) % active
			if flow {
				i = ctl.pick(pending, -1, now)
				if i < 0 {
					break
				}
			} else if weighted {
				i = choose(-1, now)
			}
			sent++
			if now.Before(until[i]) {
				if active == 1 || now.Before(until[1-i]) {
					i = n - 1
				} else {
					i = 1 - i
				}
			}
			born[sent] = start.Add(due[sent])
			if due[sent] >= 4*time.Second {
				wait = append(wait, float64(elapsed-due[sent])/1e6)
			}
			send(i, sent, now)
		}
		for _, q := range pending {
			maxDepth = max(maxDepth, len(q))
		}
		if sent+1 < len(due) {
			oldest = max(oldest, int((elapsed-due[sent+1])/ms))
		}
	}
	sort.Float64s(wait)
	w95 := -1.0
	if len(wait) > 0 {
		w95 = wait[len(wait)*95/100]
	}
	sort.Float64s(lat)
	p := func(x int) float64 {
		if len(lat) == 0 {
			return -1
		}
		return lat[len(lat)*x/100]
	}
	fmt.Printf("%d,%s,%s,%d,%d,%.2f,%.2f,%.2f,%.2f,%.2f,%.2f,%d,%d,%.2f,%d,%d,%d,%d\n", ack, loss, mode, rate, handshake, float64(good*size*8)/5e6, p(50), p(95), p(99), 100*float64(late)/float64(len(lat)), 100*float64(copies)/float64(sent), len(due)-1-received, len(due)-1-sent, w95, maxDepth, oldest, behind, rejected)
}
