package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/metacubex/mipstack"
	"github.com/metacubex/wireguard-go/conn"
	"github.com/metacubex/wireguard-go/device"
	"github.com/metacubex/wireguard-go/tun"
	"github.com/trizomx/xtun/internal/link"
)

type wgStack struct {
	*mipstack.Stack
	events chan tun.Event
	once   sync.Once
}

func (s *wgStack) File() *os.File           { return nil }
func (s *wgStack) Events() <-chan tun.Event { return s.events }
func (s *wgStack) Close() error             { s.once.Do(func() { close(s.events) }); return s.Stack.Close() }

// WG owns the buffers passed to Send. Only queued copies outlive the call.
type memoryBind struct {
	conn.Bind
	input  chan []byte
	output chan link.TimedPacket
	meter  *link.Meter
	done   chan struct{}
	lock   sync.Mutex
	stop   chan struct{}
}

func (b *memoryBind) BatchSize() int { return 32 }
func (b *memoryBind) Close() error {
	b.lock.Lock()
	defer b.lock.Unlock()
	if b.stop != nil {
		close(b.stop)
		b.stop = nil
	}
	return nil
}
func (b *memoryBind) Open(_ uint16) ([]conn.ReceiveFunc, uint16, error) {
	b.lock.Lock()
	defer b.lock.Unlock()
	if b.stop != nil {
		return nil, 0, conn.ErrBindAlreadyOpen
	}
	b.stop = make(chan struct{})
	stop := b.stop
	recv := func(bufs [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		select {
		case <-b.done:
			return 0, net.ErrClosed
		case <-stop:
			return 0, net.ErrClosed
		case p := <-b.input:
			ep, err := b.ParseEndpoint("127.0.0.1:1")
			if err != nil {
				return 0, err
			}
			eps[0] = ep
			sizes[0] = copy(bufs[0], p)
			return 1, nil
		}
	}
	return []conn.ReceiveFunc{recv}, 0, nil
}
func (b *memoryBind) Send(bufs [][]byte, _ conn.Endpoint) error {
	for _, p := range bufs {
		select {
		case <-b.done:
			return net.ErrClosed
		case b.output <- link.TimedPacket{Data: slices.Clone(p), At: time.Now()}:
		}
	}
	return nil
}

type embedded struct {
	*memoryBind
	wg       *device.Device
	cancel   context.CancelFunc
	deadline time.Time
	once     sync.Once
}

func (w *embedded) Close() error {
	w.once.Do(func() {
		close(w.done)
		w.cancel()
		w.wg.Close()
		<-embeddedSlots
	})
	return nil
}
func (w *embedded) Write(p []byte) (int, error) {
	select {
	case <-w.done:
		return 0, net.ErrClosed
	case w.input <- slices.Clone(p):
		return len(p), nil
	}
}

// xtund's single encoding goroutine owns both deadline and Read.
func (w *embedded) SetReadDeadline(d time.Time) error { w.deadline = d; return nil }
func (w *embedded) Read(p []byte) (int, error) {
	var timeout <-chan time.Time
	if !w.deadline.IsZero() {
		d := time.Until(w.deadline)
		if d <= 0 {
			return 0, os.ErrDeadlineExceeded
		}
		select {
		case queued := <-w.output:
			w.meter.Dequeue(queued.At, len(w.output)+1)
			v := queued.Data
			return copy(p, v), nil
		default:
		}
		timer := time.NewTimer(d)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-w.done:
		return 0, net.ErrClosed
	case <-timeout:
		return 0, os.ErrDeadlineExceeded
	case queued := <-w.output:
		w.meter.Dequeue(queued.At, len(w.output)+1)
		v := queued.Data
		if len(v) > len(p) {
			return 0, io.ErrShortBuffer
		}
		return copy(p, v), nil
	}
}

type datagrams interface {
	io.ReadWriteCloser
	SetReadDeadline(time.Time) error
}

var wgSettings string
var embeddedSlots = make(chan struct{}, 4)

func openBackend() (datagrams, error) {
	if wgSettings == "" {
		return net.DialUDP("udp", nil, backend)
	}
	return startEmbedded()
}

func loadEmbedded(path string) error {
	var cfg struct{ SecretKey, PublicKey string }
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	bad := errors.New("invalid embedded WG credentials")
	if json.Unmarshal(b, &cfg) != nil {
		return bad
	}
	priv, e := base64.StdEncoding.DecodeString(cfg.SecretKey)
	if e != nil || len(priv) != 32 || string(priv) == string(make([]byte, 32)) {
		return bad
	}
	pub, e := base64.StdEncoding.DecodeString(cfg.PublicKey)
	if e != nil || len(pub) != 32 || string(pub) == string(make([]byte, 32)) {
		return bad
	}
	wgSettings = fmt.Sprintf("private_key=%x\npublic_key=%x\nallowed_ip=10.0.0.2/32\n", priv, pub)
	return nil
}

func startEmbedded() (*embedded, error) {
	select {
	case embeddedSlots <- struct{}{}:
	default:
		return nil, errors.New("embedded session limit")
	}
	ok := false
	defer func() {
		if !ok {
			<-embeddedSlots
		}
	}()
	stack, e := mipstack.New(mipstack.Config{Promiscuous: true, MTU: 1360, MaxTCPConnections: 256, TCP: mipstack.TCPSocketDefaults{CongestionControl: mipstack.CongestionControlBBR}})
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		if !ok {
			cancel()
			stack.Close()
		}
	}()
	if e = stack.Start(); e != nil {
		return nil, e
	}
	if e = attachFlows(ctx, stack); e != nil {
		return nil, e
	}
	b := &memoryBind{Bind: conn.NewStdNetBind(), input: make(chan []byte, 128), meter: link.NewMeter(), output: make(chan link.TimedPacket, 512), done: make(chan struct{})}
	w := &embedded{memoryBind: b, cancel: cancel, wg: device.NewDevice(&wgStack{Stack: stack, events: make(chan tun.Event)}, b, device.NewLogger(device.LogLevelSilent, ""), 2)}
	if w.wg.IpcSet(wgSettings) != nil || w.wg.Up() != nil {
		close(b.done)
		w.wg.Close()
		return nil, errors.New("embedded WG initialization failed")
	}
	ok = true
	return w, nil
}

func (w *embedded) queueMeter() (*link.Meter, func() int) {
	return w.meter, func() int { return len(w.output) }
}
