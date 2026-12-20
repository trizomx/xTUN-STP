// Command selftest exercises two loopback paths without exposing a listener to the LAN.
package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

func probe() error {
	deadline := time.Now().Add(5 * time.Second)
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return err
	}
	defer l.Close()
	l.SetDeadline(deadline)
	u, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
	if err != nil {
		return err
	}
	defer u.Close()
	u.SetDeadline(deadline)
	c, err := net.DialTimeout("tcp4", l.Addr().String(), time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(deadline)
	s, err := l.AcceptTCP()
	if err != nil {
		return err
	}
	defer s.Close()
	s.SetDeadline(deadline)
	if _, err = io.WriteString(c, "xtun"); err != nil {
		return err
	}
	var data [4]byte
	if _, err = io.ReadFull(s, data[:]); err != nil {
		return err
	}
	d, err := net.DialUDP("udp6", nil, u.LocalAddr().(*net.UDPAddr))
	if err != nil {
		return err
	}
	defer d.Close()
	d.SetDeadline(deadline)
	if _, err = d.Write(data[:]); err != nil {
		return err
	}
	var reply [16]byte
	n, err := u.Read(reply[:])
	if err != nil {
		return err
	}
	if string(reply[:n]) != "xtun" {
		return fmt.Errorf("unexpected loopback payload")
	}
	return nil
}

func main() {
	if err := probe(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("PASS: TCP 127.0.0.1 -> UDP [::1] (loopback only)")
}
