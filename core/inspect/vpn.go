package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/internal/link"
	"github.com/metacubex/mihomo/listener"
	"github.com/metacubex/mihomo/log"
	"golang.org/x/sys/unix"
	"io"
	"net"
	"os"
	"time"
)

func receiveFD(name string) int {
	c, e := net.DialUnix("unix", nil, &net.UnixAddr{Name: "@" + name, Net: "unix"})
	if e != nil {
		return -1
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, unix.CmsgSpace(4))
	_, n, _, _, e := c.ReadMsgUnix(make([]byte, 1), buf)
	if e != nil {
		return -1
	}
	msgs, e := unix.ParseSocketControlMessage(buf[:n])
	if e != nil || len(msgs) != 1 {
		return -1
	}
	fds, e := unix.ParseUnixRights(&msgs[0])
	if e != nil || len(fds) != 1 {
		return -1
	}
	return fds[0]
}
func vpn(out *os.File) {
	var req struct {
		Socket, Node, Mode string
		Choices            map[string]string
		Config             []byte
	}
	if json.NewDecoder(io.LimitReader(os.Stdin, 2<<20)).Decode(&req) != nil {
		return
	}
	go func() { io.Copy(io.Discard, os.Stdin); os.Exit(0) }()
	fd := receiveFD(req.Socket)
	if fd < 0 {
		return
	}
	dir, _ := os.Getwd()
	C.SetHomeDir(dir)
	r := inspect(req.Config)
	if r.Error != "" {
		fmt.Fprintln(out, "INVALID")
		return
	}
	src, e := config.UnmarshalRawConfig(req.Config)
	if e != nil {
		fmt.Fprintln(out, "INVALID")
		return
	}
	raw := config.DefaultRawConfig()
	warmNode, ok := configure(raw, src, r, req.Mode, req.Node, req.Choices)
	if !ok {
		fmt.Fprintln(out, "INVALID")
		return
	}
	raw.DNS.Enable = true
	raw.DNS.Listen = ""
	raw.LogLevel = log.SILENT
	raw.Profile.StoreSelected = false
	raw.Tun.Enable = true
	raw.Tun.FileDescriptor = fd
	raw.Tun.Stack = C.TunGvisor
	raw.Tun.MTU = 1360
	raw.Tun.AutoRoute = false
	raw.Tun.AutoDetectInterface = false
	adapter.XTunDiagnostics = func(d link.Diagnostic) {
		data, _ := json.Marshal(d)
		fmt.Fprintln(out, "DIAG", string(data))
	}
	adapter.XTunQuality = func(mode string, s link.Sample) {
		data, _ := json.Marshal(s)
		fmt.Fprintln(out, "FEC", mode, string(data))
	}
	adapter.XTunStatus = func(mode string, ms int64) { fmt.Fprintln(out, "STATE", mode, ms) }
	cfg, e := config.ParseRawConfig(raw)
	if e != nil {
		fmt.Fprintln(out, "INVALID")
		return
	}
	executor.ApplyConfig(cfg, true)
	if !listener.GetTunConf().Enable {
		return
	}
	for _, provider := range cfg.RuleProviders {
		if provider.Count() == 0 {
			fmt.Fprintln(out, "EMPTY")
			return
		}
	}
	if warmNode != "" && cfg.Proxies[warmNode] != nil {
		if warm, ok := cfg.Proxies[warmNode].Adapter().(interface{ Warm(context.Context) error }); ok {
			ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
			defer cancel()
			if err := warm.Warm(ctx); err != nil {
				fmt.Fprintln(out, "FAIL", adapter.XTunReason(err))
				return
			}
		}
	}
	fmt.Fprintln(out, "READY")
	select {}
}
