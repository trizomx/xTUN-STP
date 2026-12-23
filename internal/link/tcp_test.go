package link

import (
	"reflect"
	"testing"
	"time"
)

func TestOrderQueue(t *testing.T) {
	var got []byte
	q := orderQueue{next: 1, waiting: make(map[uint64][]byte), emit: func(b []byte) { got = append(got, b[0]) }}
	now := time.Now()
	push := func(id uint64, n int) bool { b := make([]byte, n); b[0] = byte(id); return q.push(id, b, now) }
	push(3, 1024)
	push(2, 80)
	push(2, 80)
	push(3, 1024)
	if !reflect.DeepEqual(got, []byte{2}) {
		t.Fatal(got)
	}
	push(1, 1024)
	push(5, 1024)
	q.flush(now.Add(74 * time.Millisecond))
	if !reflect.DeepEqual(got, []byte{2, 1, 3}) {
		t.Fatal(got)
	}
	q.flush(now.Add(75 * time.Millisecond))
	push(4, 1024)
	push(4, 1024)
	if !reflect.DeepEqual(got, []byte{2, 1, 3, 5, 4}) || len(q.waiting) != 0 || push(99999, 1200) {
		t.Fatal(got)
	}
}
