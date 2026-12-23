package main

import "time"

// Only used on the plaintext test source. Never consulted by the scheduler.
type trace struct {
	ends               map[uint16]uint32
	overlaps, segments int
}

func (t *trace) sample(b []byte) {
	if len(b) < 40 || b[0]>>4 != 4 || b[9] != 6 {
		return
	}
	h := 4 * int(b[0]&15)
	if h < 20 || len(b) < h+20 {
		return
	}
	port := be.Uint16(b[h:])
	n := len(b) - h - 4*int(b[h+12]>>4)
	if port < 8081 || n <= 0 {
		return
	}
	if t.ends == nil {
		t.ends = make(map[uint16]uint32)
	}
	seq := be.Uint32(b[h+4:])
	last, ok := t.ends[port]
	if ok && int32(seq-last) < 0 {
		t.overlaps++
	}
	t.segments++
	if !ok || int32(seq+uint32(n)-last) > 0 {
		t.ends[port] = seq + uint32(n)
	}
}

// Compare only sender timestamps covered by returned delivery reports.
func ahead(g *group, i int, ref time.Time) bool {
	count := 0
	for j := range g {
		if i != j && g[j].l != nil && g[j].progress.Sub(ref) >= 8*ms {
			count++
		}
	}
	return count >= 2
}
