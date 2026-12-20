package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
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
		Socket, Node string
		Config       []byte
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
	if inspect(req.Config).Error != "" {
		fmt.Fprintln(out, "INVALID")
		return
	}
	src, e := config.UnmarshalRawConfig(req.Config)
	if e != nil {
		fmt.Fprintln(out, "INVALID")
		return
	}
	raw := config.DefaultRawConfig()
	raw.Proxy = src.Proxy
	raw.DNS = src.DNS
	raw.Hosts = src.Hosts
	raw.DNS.Enable = true
	raw.DNS.Listen = ""
	raw.LogLevel = log.SILENT
	raw.Profile.StoreSelected = false
	raw.Tun.Enable = true
	raw.Tun.FileDescriptor = fd
	raw.Tun.Stack = C.TunGvisor
	raw.Tun.MTU = 1380
	raw.Tun.AutoRoute = false
	raw.Tun.AutoDetectInterface = false
	if req.Node == "" {
		if len(src.Rule) == 0 || len(src.RuleProvider) > 0 {
			fmt.Fprintln(out, "INVALID")
			return
		}
		raw.ProxyGroup = src.ProxyGroup
		raw.Rule = src.Rule
		raw.SubRules = src.SubRules
	} else {
		found := false
		for _, p := range src.Proxy {
			if p["name"] == req.Node {
				found = true
			}
		}
		if !found {
			return
		}
		raw.ProxyGroup = []map[string]any{{"type": "select", "name": "XTUN-SELECTED", "proxies": []any{req.Node}}}
		raw.Rule = []string{"MATCH,XTUN-SELECTED"}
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
	if req.Node != "" {
		if warm, ok := cfg.Proxies[req.Node].Adapter().(interface{ Warm(context.Context) error }); ok {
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
