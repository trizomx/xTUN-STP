// Package link defines the bounded stream framing shared by the relay and adapter.
package link

import (
	"encoding/binary"
	"errors"
	"io"
)

const (
	Hello byte = iota + 1
	Session
	Bind
	Confirm
	Ready
	Payload
	Ping
	Denied
	Configure
	Feedback
	Nack
)
const Probe = "XT4B"
const Proof = "XT4C"
const Pong = "XT4P"
const Size = 32
const Max = 65507

func Write(w io.Writer, kind byte, data []byte) error {
	if len(data) > Max {
		return errors.New("oversize")
	}
	b := make([]byte, len(data)+4)
	b[0] = 4
	b[1] = kind
	binary.BigEndian.PutUint16(b[2:4], uint16(len(data)))
	copy(b[4:], data)
	n, e := w.Write(b)
	if e == nil && n != len(b) {
		e = io.ErrShortWrite
	}
	return e
}
func Read(r io.Reader) (byte, []byte, error) {
	var h [4]byte
	if _, e := io.ReadFull(r, h[:]); e != nil {
		return 0, nil, e
	}
	n := int(binary.BigEndian.Uint16(h[2:]))
	if h[0] != 4 || n > Max {
		return 0, nil, errors.New("invalid frame")
	}
	b := make([]byte, n)
	_, e := io.ReadFull(r, b)
	return h[1], b, e
}
