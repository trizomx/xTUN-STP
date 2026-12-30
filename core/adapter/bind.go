package adapter

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"github.com/metacubex/mihomo/internal/link"
	"github.com/metacubex/wireguard-go/conn"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// The UDP socket carries binding refreshes and encrypted receive traffic.
// Send is used by WireGuard for every outbound packet, including handshakes.
type returnBind struct {
	conn.Bind
	active          atomic.Int32
	remote          string
	cancel          func()
	rx              *link.Receiver
	fecMode         string
	stream          net.Conn
	udp             *net.UDPConn
	id              []byte
	mode            string
	done            chan struct{}
	once            sync.Once
	writeMu, openMu sync.Mutex
	stop            chan struct{}
	queue           chan link.TimedPacket
	pongs           chan []byte
}

func (b *returnBind) status() string {
	if b.udp == nil {
		return b.mode + "_" + strconv.Itoa(int(b.active.Load()))
	}
	return b.mode
}
func (b *returnBind) shutdown() {
	b.once.Do(func() {
		close(b.done)
		if b.udp != nil {
			b.udp.Close()
		} else {
			b.cancel()
		}
		b.stream.Close()
	})
}
func (b *returnBind) BatchSize() int {
	if b.udp != nil {
		return 32
	}
	return 1
}
func (b *returnBind) Open(_ uint16) ([]conn.ReceiveFunc, uint16, error) {
	b.openMu.Lock()
	defer b.openMu.Unlock()
	if b.stop != nil {
		return nil, 0, conn.ErrBindAlreadyOpen
	}
	stop := make(chan struct{})
	b.stop = stop
	remote := b.remote
	var port uint16
	if b.udp != nil {
		remote = b.udp.RemoteAddr().String()
		port = uint16(b.udp.LocalAddr().(*net.UDPAddr).Port)
	}
	receive := func(pkts [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		select {
		case <-stop:
			return 0, net.ErrClosed
		case <-b.done:
			return 0, net.ErrClosed
		case data := <-b.queue:
			for i := 0; ; i++ {
				ep, e := b.ParseEndpoint(remote)
				if e != nil {
					return 0, e
				}
				eps[i] = ep
				sizes[i] = copy(pkts[i], data.Data)
				if b.rx != nil {
					b.rx.Meter.Dequeue(data.At, len(b.queue)+1)
					b.rx.Meter.WGBytes(sizes[i])
				}
				if i+1 >= len(pkts) || i+1 >= b.BatchSize() {
					return i + 1, nil
				}
				select {
				case data = <-b.queue:
				default:
					return i + 1, nil
				}
			}
		}
	}
	return []conn.ReceiveFunc{receive}, port, nil
}
func (b *returnBind) Close() error {
	b.openMu.Lock()
	defer b.openMu.Unlock()
	if b.stop != nil {
		close(b.stop)
		b.stop = nil
	}
	return nil
}
func (b *returnBind) frame(kind byte, data []byte) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	b.stream.SetWriteDeadline(time.Now().Add(10 * time.Second))
	e := link.Write(b.stream, kind, data)
	if e != nil {
		b.shutdown()
	}
	return e
}
func (b *returnBind) Send(bufs [][]byte, _ conn.Endpoint) error {
	for _, pkt := range bufs {
		if e := b.frame(link.Payload, pkt); e != nil {
			return e
		}
	}
	return nil
}
func (b *returnBind) read() {
	defer b.shutdown()
	buf := make([]byte, link.Max)
	var deadline time.Time
	enqueue := func(pkts [][]byte) bool {
		for _, pkt := range pkts {
			select {
			case b.queue <- link.TimedPacket{Data: pkt, At: time.Now()}:
			case <-b.done:
				return false
			}
		}
		return true
	}
	for {
		if next := b.rx.OrderDeadline(); !next.Equal(deadline) {
			if err := b.udp.SetReadDeadline(next); err != nil {
				return
			}
			deadline = next
		}
		n, e := b.udp.Read(buf)
		if err, ok := e.(net.Error); ok && err.Timeout() && !deadline.IsZero() {
			if !enqueue(b.rx.FlushOrder(time.Now())) {
				return
			}
			continue
		}
		if e != nil {
			return
		}
		if n > 36 && n <= 512 && string(buf[:4]) == "XT1Q" {
			if b.rx.ReadDiagnostic(buf[:n], buf[4:20]) != nil {
				select {
				case b.pongs <- bytes.Clone(buf[:n]):
				default:
				}
			}
		} else if n == 20 && string(buf[:4]) == link.Pong {
			select {
			case b.pongs <- bytes.Clone(buf[4:n]):
			default:
			}
		} else if n == 28 && string(buf[:4]) == "XT4W" {
			b.rx.Tail(buf[:n], time.Now())
		} else {
			if !enqueue(b.rx.Accept(buf[:n], time.Now())) {
				return
			}
		}
	}
}
func (b *returnBind) monitor() {
	defer b.shutdown()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	refresh := time.NewTicker(15 * time.Second)
	defer refresh.Stop()
	stats := time.NewTicker(2 * time.Second)
	defer stats.Stop()
	var rtt, jitter int64
	rtt = -1
	var sent time.Time
	var nonce []byte
	missed := 0
	report := func(ms int64, server *link.Interval) {
		if b.udp != nil && b.rx.Meter != nil {
			XTunDiagnostics(link.Diagnostic{Family: b.mode, Client: b.rx.Meter.Snapshot(len(b.queue)), Server: server, Loss: b.rx.LossWindow(), RTT: ms})
		}
	}
	var pending <-chan time.Time
	var wake <-chan struct{}
	if b.rx != nil {
		wake = b.rx.Wake
	}
	for {
		select {
		case <-b.done:
			return
		case <-wake:
			wake = nil
			pending = time.After(6 * time.Millisecond)
		case <-pending:
			ids, more := b.rx.Requests(time.Now(), rtt)
			if len(ids) > 0 && b.frame(link.Nack, ids) != nil {
				return
			}
			if more {
				pending = time.After(6 * time.Millisecond)
			} else {
				pending = nil
				wake = b.rx.Wake
			}
		case <-stats.C:
			if b.udp == nil {
				XTunStatus(b.status(), rtt)
				continue
			}
			sample := b.rx.Report(time.Now())
			sample.RTT, sample.Jitter = rtt, jitter
			payload, _ := json.Marshal(sample)
			if b.frame(link.Feedback, payload) != nil {
				return
			}
			XTunQuality(b.fecMode, sample)
		case <-refresh.C:
			if b.udp == nil {
				continue
			}
			if _, e := b.udp.Write(append([]byte(link.Probe), b.id...)); e != nil {
				return
			}
		case <-tick.C:
			if missed > 0 {
				report(-1, nil)
			}
			if missed >= 3 {
				return
			}
			nonce = make([]byte, 16)
			rand.Read(nonce)
			sent = time.Now()
			missed++
			if b.frame(link.Ping, nonce) != nil {
				return
			}
		case data := <-b.pongs:
			var server *link.Interval
			if b.udp != nil && len(data) > 16 {
				server = b.rx.ReadDiagnostic(data, nonce)
				if server == nil {
					continue
				}
				data = data[4:20]
			}
			if bytes.Equal(data, nonce) && len(nonce) == 16 {
				missed = 0
				nonce = nil
				next := time.Since(sent).Milliseconds()
				if rtt > 0 {
					jitter = next - rtt
					if jitter < 0 {
						jitter = -jitter
					}
				}
				rtt = next
				XTunStatus(b.status(), rtt)
				report(rtt, server)
			}
		}
	}
}
