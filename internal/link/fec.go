package link

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/klauspost/reedsolomon"
)

// Each session has its own TLS exporter key and sequence space. Data and
// parity are authenticated before a receiver allocates any decoder state.
const (
	header      = 16
	tag         = 16
	maxShard    = 1472
	ExportLabel = "EXPORTER-xTUN-1.4-FEC-ARQ"
)

var be = binary.BigEndian

func Key(c *tls.Conn) ([]byte, error) {
	state := c.ConnectionState()
	return state.ExportKeyingMaterial(ExportLabel, nil, 32)
}

type Options struct {
	Enable    bool    `json:"enable"`
	Mode      string  `json:"mode"`
	Algorithm string  `json:"algorithm"`
	Data      int     `json:"data-shards"`
	Parity    int     `json:"parity-shards"`
	Delay     int     `json:"max-delay"`
	Cap       float64 `json:"max-overhead"`
}

func ParseOptions(value any) (Options, error) {
	o := Options{true, "auto", "reed-solomon", 8, 2, 5, .30}
	invalid := errors.New("invalid FEC settings")
	if value != nil {
		fields, ok := value.(map[string]any)
		if !ok {
			return o, invalid
		}
		for k, v := range fields {
			switch k {
			case "enable", "mode", "algorithm", "data-shards", "parity-shards", "max-delay", "max-overhead":
			default:
				return o, invalid
			}
			if v == nil {
				return o, invalid
			}
		}
		b, e := json.Marshal(fields)
		if e != nil || json.Unmarshal(b, &o) != nil {
			return o, invalid
		}
	}
	if o.Mode != "auto" && o.Mode != "fixed" && o.Mode != "off" || o.Algorithm != "reed-solomon" || o.Delay < 1 || o.Delay > 30 || o.Data < 2 || o.Data > 16 || o.Parity < 1 || o.Parity > 4 || o.Parity > o.Data || o.Cap < .05 || o.Cap > 1 || math.IsNaN(o.Cap) {
		return o, invalid
	}
	if !o.Enable {
		o.Mode = "off"
	}
	return o, nil
}

type codecs map[[2]int]reedsolomon.Encoder

func (c codecs) get(k, m int) reedsolomon.Encoder {
	id := [2]int{k, m}
	if c[id] == nil {
		c[id], _ = reedsolomon.New(k, m, reedsolomon.WithMaxGoroutines(1))
	}
	return c[id]
}

type Encoder struct {
	smoothed float64
	measured bool
	Options
	key      []byte
	send     func([]byte) error
	codecs   codecs
	base     uint64
	parts    [][]byte
	width    int
	credit   float64
	deadline time.Time
	k, m     int
}

func NewEncoder(o Options, key []byte, send func([]byte) error) *Encoder {
	e := &Encoder{Options: o, key: key, codecs: codecs{}, send: send}
	e.k, e.m = o.Data, o.Parity
	if o.Mode == "off" {
		e.k, e.m = 1, 0
	}
	if o.Mode == "auto" {
		e.k, e.m = 10, 1
	}
	return e
}
func (e *Encoder) Deadline() time.Time { return e.deadline }
func mac(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)[:tag]
}
func (e *Encoder) emit(idx, k, m int, parity bool, body []byte) error {
	b := make([]byte, header+len(body), header+len(body)+tag)
	copy(b, "XT4D")
	be.PutUint64(b[4:], e.base)
	b[12], b[13], b[14] = byte(idx), byte(k), byte(m)
	if parity {
		b[15] = 1
	}
	copy(b[header:], body)
	return e.send(append(b, mac(e.key, b)...))
}

// Push sends systematic data immediately. Only coding buffers wait for a peer.
func (e *Encoder) Push(p []byte, now time.Time) error {
	if len(p) < 32 || len(p)+header+2+tag > Max {
		return errors.New("invalid WG length")
	}
	if !e.deadline.IsZero() && !now.Before(e.deadline) || len(p)+2 > maxShard {
		if err := e.Flush(); err != nil {
			return err
		}
	}
	body := make([]byte, len(p)+2)
	be.PutUint16(body, uint16(len(p)))
	copy(body[2:], p)
	if e.m == 0 || len(body) > maxShard {
		err := e.emit(0, 1, 0, false, body)
		e.base++
		return err
	}
	if err := e.emit(len(e.parts), e.k, e.m, false, body); err != nil {
		return err
	}
	if len(e.parts) == 0 {
		e.deadline = now.Add(time.Duration(e.Delay) * time.Millisecond)
	}
	e.parts = append(e.parts, body)
	if len(body) > e.width {
		e.width = len(body)
	}
	e.credit = math.Min(4*(maxShard+header+tag), e.credit+float64(len(body)+header+tag)*e.Cap)
	if len(e.parts) == e.k {
		return e.Flush()
	}
	return nil
}
func (e *Encoder) Flush() error {
	k := len(e.parts)
	if k == 0 {
		return nil
	}
	defer func() { e.base += uint64(k); e.parts = nil; e.width = 0; e.deadline = time.Time{} }()
	if k < 2 {
		return nil
	}
	m := (k*e.m + e.k - 1) / e.k
	cost := float64(header + tag + e.width)
	if m > int(e.credit/cost) {
		m = int(e.credit / cost)
	}
	if m == 0 {
		return nil
	}
	shards := make([][]byte, k+m)
	for i := range shards {
		shards[i] = make([]byte, e.width)
		if i < k {
			copy(shards[i], e.parts[i])
		}
	}
	if err := e.codecs.get(k, m).Encode(shards); err != nil {
		return err
	}
	for j := 0; j < m; j++ {
		if err := e.emit(j, k, m, true, shards[k+j]); err != nil {
			return err
		}
		e.credit -= cost
	}
	return nil
}

// Feedback is a rolling two-second sample over the authenticated uplink.
type Sample struct {
	Hybrid, Deferred                                                    uint64
	ARQ                                                                 bool
	Requests, Retransmitted, RetryBytes                                 uint64
	Total, Lost, Residual, Recovered, Reordered, DataBytes, ParityBytes uint64
	K, M                                                                int
	RTT, Jitter                                                         int64
}

func (e *Encoder) Adapt(s Sample) error {
	if e.Mode != "auto" || s.Total < 64 || s.Lost > s.Total {
		return nil
	}
	loss := float64(s.Lost) / float64(s.Total)
	// Increase protection promptly, decay over several two-second reports.
	// A single RTT difference does not identify congestion.
	if !e.measured || loss >= e.smoothed {
		e.smoothed = loss
		e.measured = true
	} else {
		e.smoothed = .65*e.smoothed + .35*loss
	}
	k, m := 10, 1
	switch {
	case e.smoothed >= .075:
		k, m = 10, 3
	case e.smoothed >= .035:
		k, m = 8, 2
	case e.smoothed >= .015:
		k, m = 12, 2
	case e.smoothed < .002:
		k, m = 1, 0
	case e.smoothed < .01:
		k, m = 12, 1
	}
	// Avoid selecting a target persistently above the configured budget.
	for m > 1 && float64(m) > e.Cap*float64(k)+1e-9 {
		m--
	}
	if k == e.k && m == e.m {
		return nil
	}
	if err := e.Flush(); err != nil {
		return err
	}
	e.k, e.m = k, m
	return nil
}
