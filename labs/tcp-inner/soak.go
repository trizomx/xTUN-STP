package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"sync/atomic"
	"time"
)

var duration = 6 * time.Second
var windowEnd = 10 * time.Second
var blackhole bool
var silenced atomic.Int64

func setup(scene string) {
	if v := os.Getenv("LAB_SECONDS"); v != "" {
		n, e := strconv.Atoi(v)
		must(e)
		if n < 6 || n > 600 {
			panic("LAB_SECONDS outside 6..600")
		}
		duration = time.Duration(n) * time.Second
		windowEnd = 4*time.Second + duration
	}
	blackhole = scene == "silent"
}

// A bounded histogram avoids storing one measurement per transmitted packet.
type histogram [10002]uint32

func (h *histogram) add(d time.Duration) { h[min(len(h)-1, max(0, int(d/ms)))]++ }
func (h *histogram) p95() int {
	var count uint64
	for _, v := range h {
		count += uint64(v)
	}
	k := count * 95 / 100
	for i, v := range h {
		if uint64(v) > k {
			return i
		}
		k -= uint64(v)
	}
	return -1
}
func window(start time.Time, before int64, total *atomic.Int64, hits chan int, rt *[]int) {
	last := before
	for d := 5 * time.Second; d <= duration; d += 5 * time.Second {
		time.Sleep(time.Until(start.Add(4*time.Second + d)))
		cur := total.Load()
		var sub []int
		for n := len(hits); n > 0; n-- {
			v := <-hits
			*rt = append(*rt, v)
			sub = append(sub, v)
		}
		m := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
		metrics.Read(m)
		fd, _ := os.ReadDir("/proc/self/fd")
		fmt.Fprintf(os.Stderr, "window %d %.2f %d %d %d %.2f %d %d\n", d/time.Second, float64(cur-last)*8/5e6, len(sub), pct(sub, 95), pct(sub, 99), float64(m[0].Value.Uint64())/(1<<20), runtime.NumGoroutine(), len(fd))
		last = cur
	}
	time.Sleep(time.Until(start.Add(windowEnd)))
}
