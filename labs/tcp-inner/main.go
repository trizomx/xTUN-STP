package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"sort"
	"strconv"
	"sync/atomic"
	"time"
)

func connect(a, b host, port uint16) (net.Conn, net.Conn) {
	addr := netip.AddrPortFrom(a.addr, port)
	l, e := a.stack.ListenTCPAddrPort(addr)
	must(e)
	c, e := b.stack.DialTCPAddrPort(addr)
	must(e)
	s, e := l.Accept()
	must(e)
	return s, c
}
func pct(x []int, n int) int {
	if len(x) == 0 {
		return -1
	}
	sort.Ints(x)
	return x[len(x)*n/100]
}
func main() {
	if len(os.Args) != 4 {
		panic("fixed|ordered|tuned|burst|repair|hold none|loss|cut|all|silent 1|5")
	}
	mode, scene := os.Args[1], os.Args[2]
	streams, _ := strconv.Atoi(os.Args[3])
	if (mode != "fixed" && mode != "tuned" && mode != "ordered" && mode != "burst" && mode != "repair" && mode != "hold") || (streams != 1 && streams != 5) {
		panic("bad args")
	}
	setup(scene)
	probes := int(duration / (50 * ms))
	crash := ""
	switch scene {
	case "cut", "all":
		crash = scene
	case "loss", "none", "silent":
	default:
		panic("bad scene")
	}
	var auth *session
	if os.Getenv("LAB_TLS") == "1" {
		auth = newSession()
	}
	pStart := time.Now()
	r := relay{tuned: mode != "fixed", dynamic: mode != "ordered" && mode != "fixed", burst: mode == "burst", repair: mode == "repair" || mode == "hold", hold: mode == "hold"}
	a, b := endpoint("10.1.1.1", 1280), endpoint("10.1.1.2", 1280)
	src, dst := a.dev, b.dev
	switch os.Getenv("LAB_UPLINK") {
	case "":
		if auth != nil {
			panic("LAB_TLS needs WG")
		}
		go path(b, a, 20*ms, false, false)
	case "wg", "xhttp":
		src, dst, r.up = encrypted(a, b, os.Getenv("LAB_UPLINK") == "xhttp", auth)
	default:
		panic("bad LAB_UPLINK")
	}
	p := newPool(scene == "loss", auth)
	r.p = p
	for i := 0; i < lanes; i++ {
		l := <-p.ready
		r.g[l.idx].attach(l)
	}
	fmt.Fprintf(os.Stderr, "startup_ms %d\n", time.Since(pStart)/ms)
	var stop atomic.Bool
	done := make(chan stats)
	go r.run(src, dst, crash, &stop, done)
	server, client := connect(a, b, 8080)
	go func() {
		var b [8]byte
		for {
			_, e := io.ReadFull(server, b[:])
			must(e)
			_, e = server.Write(b[:])
			must(e)
		}
	}()
	var total, blocked atomic.Int64
	var writers []net.Conn
	data := make([]byte, 65536)
	for i := range data {
		data[i] = byte(i*19 + i/251)
	}
	for i := 0; i < streams; i++ {
		s, c := connect(a, b, uint16(8081+i))
		writers = append(writers, s)
		go func() {
			buf := make([]byte, len(data))
			for {
				_, e := io.ReadFull(c, buf)
				must(e)
				if !bytes.Equal(data, buf) {
					panic("corrupt data")
				}
				total.Add(int64(len(data)))
			}
		}()
	}
	var rt []int

	start := time.Now()
	origin.Store(&start)
	go func() {
		var probe [8]byte
		for i := 0; i < probes; i++ {
			due := start.Add(4*time.Second + time.Duration(i)*50*ms)
			time.Sleep(time.Until(due))
			be.PutUint64(probe[:], uint64(due.Sub(start)))
			_, e := client.Write(probe[:])
			must(e)

		}
	}()
	hits := make(chan int, probes)
	go func() {
		var b [8]byte
		for {
			_, e := io.ReadFull(client, b[:])
			must(e)
			due := time.Duration(be.Uint64(b[:]))
			latency := time.Since(start) - due
			if scene == "cut" || scene == "all" || scene == "silent" {
				if due == 5*time.Second || due == 7500*ms {
					fmt.Fprintf(os.Stderr, "probe_at_fault %d %d\n", due/ms, latency/ms)
				}
			}
			hits <- int(latency / ms)
		}
	}()
	for _, s := range writers {
		go func() {
			for {
				t := time.Now()
				k, e := s.Write(data)
				must(e)
				if k != len(data) {
					panic("short write")
				}
				if time.Since(t) > 10*ms {
					blocked.Add(1)
				}
			}
		}()
	}
	time.Sleep(time.Until(start.Add(4 * time.Second)))
	measure := time.Now()
	before := total.Load()
	window(start, before, &total, hits, &rt)
	rate := float64(total.Load()-before) * 8 / time.Since(measure).Seconds() / 1e6
	time.Sleep(time.Until(start.Add(windowEnd + 2*time.Second)))
	stop.Store(true)
	st := <-done
	for len(hits) > 0 {
		rt = append(rt, <-hits)
	}
	if r.up != nil {
		fmt.Fprintf(os.Stderr, "feedback %s %s %d frames %d records %d\n", mode, scene, streams, r.up.frames.Load(), r.up.reports.Load())
	}
	fmt.Fprintf(os.Stderr, "silent_drops %d\n", silenced.Load())
	fmt.Printf("%s,%s,%d,%.2f,%d,%d,%d,%d,%d,%d,%d,%.3f,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", mode, scene, streams, rate, pct(rt, 50), pct(rt, 95), pct(rt, 99), len(rt), probes-len(rt), st.depths.p95(), st.drops, 100*float64(st.copies)/float64(st.originals), st.forced, st.lo, st.hi, st.failed, st.rejoined, st.longest, injected.Load(), blocked.Load(), st.queue, st.segments, st.overlaps, st.skipped, st.maxGap, st.stalls)
}
