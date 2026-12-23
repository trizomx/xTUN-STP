package main

import (
	"bufio"
	"crypto/ecdh"
	"crypto/rand"
	"fmt"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"
	"io"
	"net"
	"os"
	"sync/atomic"
	"time"
)

// Local experimental transport: neither WG peer uses an external UDP socket.
type memoryBind struct {
	conn.Bind
	rx, tx chan []byte
	closed chan struct{}
}

func (m *memoryBind) BatchSize() int { return 1 }
func (m *memoryBind) Open(_ uint16) ([]conn.ReceiveFunc, uint16, error) {
	ep, e := m.ParseEndpoint("127.0.0.1:51820")
	if e != nil {
		return nil, 0, e
	}
	stop := make(chan struct{})
	m.closed = stop
	return []conn.ReceiveFunc{func(buf [][]byte, n []int, eps []conn.Endpoint) (int, error) {
		select {
		case <-stop:
			return 0, net.ErrClosed
		case p := <-m.rx:
			if len(p) > len(buf[0]) {
				return 0, io.ErrShortBuffer
			}
			n[0] = copy(buf[0], p)
			eps[0] = ep
			return 1, nil
		}
	}}, 51820, nil
}
func (m *memoryBind) Close() error {
	if m.closed != nil {
		close(m.closed)
		m.closed = nil
	}
	return nil
}
func (m *memoryBind) Send(ps [][]byte, _ conn.Endpoint) error {
	for _, b := range ps {
		m.tx <- append([]byte(nil), b...)
	}
	return nil
}

// Only Read (C) and Write (phone) are used by the downstream scheduler.
type encryptedPort struct {
	tun.Device
	bind *memoryBind
}

func (p encryptedPort) Read(buf [][]byte, sizes []int, off int) (int, error) {
	b := <-p.bind.tx
	if len(b) > len(buf[0])-off {
		return 0, io.ErrShortBuffer
	}
	sizes[0] = copy(buf[0][off:], b)
	return 1, nil
}
func (p encryptedPort) Write(buf [][]byte, off int) (int, error) {
	for _, b := range buf {
		p.bind.rx <- b[off:]
	}
	return len(buf), nil
}

type uplink struct {
	compact         bool
	reports, frames atomic.Uint64
	send            chan arrival
	feedback        chan receipt
}
type receipt struct {
	idx     int
	gen, id uint64
}

func encrypted(a, b host, useXHTTP bool, auth *session) (tun.Device, tun.Device, *uplink) {
	var binds [2]*memoryBind
	var keys [2]*ecdh.PrivateKey
	for i := range binds {
		k, e := ecdh.X25519().GenerateKey(rand.Reader)
		must(e)
		keys[i] = k
		binds[i] = &memoryBind{Bind: conn.NewDefaultBind(), rx: make(chan []byte, 8192), tx: make(chan []byte, 8192)}
	}
	hosts := [2]host{a, b}
	for i, h := range hosts {
		wg := device.NewDevice(h.dev, binds[i], device.NewLogger(device.LogLevelError, "lab "))
		conf := fmt.Sprintf("private_key=%x\nlisten_port=0\npublic_key=%x\nallowed_ip=%s/32\n", keys[i].Bytes(), keys[1-i].PublicKey().Bytes(), hosts[1-i].addr)
		if i == 1 {
			conf += "endpoint=127.0.0.1:51820\n"
		}
		must(wg.IpcSet(conf))
		must(wg.Up())
	}
	var src, dst net.Conn
	if useXHTTP {
		ln, e := net.Listen("tcp4", "127.0.0.1:19105")
		must(e)
		defer ln.Close()
		src, e = net.DialTimeout("tcp4", "127.0.0.1:19110", time.Second)
		must(e)
		_, e = src.Write([]byte("XT"))
		must(e)
		must(ln.(*net.TCPListener).SetDeadline(time.Now().Add(4 * time.Second)))
		dst, e = ln.Accept()
		must(e)
		var marker [2]byte
		_, e = io.ReadFull(dst, marker[:])
		must(e)
		if string(marker[:]) != "XT" {
			panic("bad local test preface")
		}
	} else {
		src, dst = net.Pipe()
	}
	if auth != nil {
		src, dst = auth.bindUp(src, dst)
	}
	u := &uplink{send: make(chan arrival, 16384), feedback: make(chan receipt, 16384), compact: os.Getenv("LAB_ACK") == "batch"}
	go u.encode(src, binds[1].tx)
	go u.decode(dst, binds[0].rx)
	return encryptedPort{a.dev, binds[0]}, encryptedPort{b.dev, binds[1]}, u
}

// Zero length selects a delivery report. Other records contain encrypted WG frames.
func (u *uplink) encode(w io.Writer, up <-chan []byte) {
	bw := bufio.NewWriterSize(w, 65536)
	tick := time.NewTicker(ms)
	var cursors [lanes]receipt
	write := func(r receipt) {
		var h [19]byte
		h[2] = byte(r.idx)
		be.PutUint64(h[3:], r.gen)
		be.PutUint64(h[11:], r.id)
		_, err := bw.Write(h[:])
		must(err)
		u.reports.Add(1)
	}
	last := time.Now()
	for now := range tick.C {
		if now.Sub(last) >= 5*ms {
			var dirty [lanes]bool
			for n := len(u.send); n > 0; n-- {
				a := <-u.send
				u.frames.Add(1)
				idx := a.l.idx
				if !u.compact {
					write(receipt{idx, a.l.gen, a.id})
					continue
				}
				// Count every complete frame (including copies) in TCP delivery order.
				if cursors[idx].gen > a.l.gen {
					continue
				}
				if cursors[idx].gen != a.l.gen {
					cursors[idx] = receipt{idx, a.l.gen, 0}
				}
				cursors[idx].id++
				dirty[idx] = true
			}
			for i, changed := range dirty {
				if changed {
					write(cursors[i])
				}
			}
			last = now
		}
		for n := len(up); n > 0; n-- {
			b := <-up
			var h [2]byte
			be.PutUint16(h[:], uint16(len(b)))
			_, e := bw.Write(h[:])
			must(e)
			_, e = bw.Write(b)
			must(e)
		}
		must(bw.Flush())
	}
}
func (u *uplink) decode(r io.Reader, in chan<- []byte) {
	q := make(chan packet, 16384)
	go func() {
		for p := range q {
			time.Sleep(time.Until(p.at))
			if len(p.b) == 17 {
				u.feedback <- receipt{int(p.b[0]), be.Uint64(p.b[1:]), be.Uint64(p.b[9:])}
			} else {
				in <- p.b
			}
		}
	}()
	br := bufio.NewReaderSize(r, 65536)
	for {
		var h [2]byte
		_, e := io.ReadFull(br, h[:])
		must(e)
		n := int(be.Uint16(h[:]))
		if n == 0 {
			n = 17
		} else if n < 32 || n > 1500 {
			panic("bad WG size")
		}
		b := make([]byte, n)
		_, e = io.ReadFull(br, b)
		must(e)
		q <- packet{time.Now().Add(20 * ms), b}
	}
}
