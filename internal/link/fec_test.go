package link

import (
	"bytes"
	"testing"
	"time"
)

func TestSystematicFEC(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	now := time.Unix(1, 0)
	o, err := ParseOptions(map[string]any{"mode": "fixed", "max-overhead": 1})
	if err != nil {
		t.Fatal(err)
	}
	var wire, original [][]byte
	e := NewEncoder(o, key, func(b []byte) error { wire = append(wire, bytes.Clone(b)); return nil })
	for i := 0; i < 8; i++ {
		b := bytes.Repeat([]byte{byte(i + 1)}, 32+100*i)
		b[0] = 4
		original = append(original, b)
		if err := e.Push(b, now); err != nil {
			t.Fatal(err)
		}
		if len(wire) < i+1 {
			t.Fatal("data delayed")
		}
	}
	if len(wire) != 10 {
		t.Fatal(len(wire))
	}
	for a := 0; a < 10; a++ {
		for b := a + 1; b < 10; b++ {
			r := NewReceiver(key)
			seen := map[byte]bool{}
			bad := bytes.Clone(wire[0])
			bad[16] ^= 1
			if len(r.Accept(bad, now)) != 0 {
				t.Fatal("unauthenticated")
			}
			for i := 9; i >= 0; i-- {
				if i == a || i == b {
					continue
				}
				for _, d := range r.Accept(wire[i], now) {
					n := d[1]
					if seen[n] || !bytes.Equal(d, original[n-1]) {
						t.Fatal("duplicate or corrupted")
					}
					seen[n] = true
				}
				if len(r.Accept(wire[i], now)) != 0 {
					t.Fatal("replay")
				}
			}
			if len(seen) != 8 {
				t.Fatal(a, b, len(seen))
			}
			s := r.Report(now.Add(time.Second))
			if s.Residual != 0 || s.Total != 8 {
				t.Fatal(s)
			}
		}
	}
}
func TestShortGroupAndBudget(t *testing.T) {
	o, _ := ParseOptions(map[string]any{"mode": "fixed"})
	var wire [][]byte
	now := time.Now()
	e := NewEncoder(o, []byte("test"), func(p []byte) error { wire = append(wire, p); return nil })
	for i := 0; i < 4; i++ {
		if err := e.Push([]byte("\x04"+string(bytes.Repeat([]byte{1}, 63))), now); err != nil {
			t.Fatal(err)
		}
	}
	if !e.Deadline().Equal(now.Add(5 * time.Millisecond)) {
		t.Fatal("deadline")
	}
	if err := e.Flush(); err != nil || len(wire) != 5 {
		t.Fatal(err, len(wire))
	}
	r := NewReceiver([]byte("test"))
	for _, i := range []int{0, 2, 3, 4} {
		r.Accept(wire[i], now)
	}
	if s := r.Report(now.Add(time.Second)); s.Lost != 1 || s.Recovered != 1 || s.Residual != 0 {
		t.Fatal(s)
	}
	if err := e.Push(wire[0], now); err != nil {
		t.Fatal(err)
	}
	if e.Flush() != nil || len(wire) != 6 {
		t.Fatal("singleton parity")
	}
}
