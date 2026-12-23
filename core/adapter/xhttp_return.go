package adapter

import (
	"context"
	"errors"
	"net"
	"net/netip"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/internal/link"
)

const returnSNI = "aws-br-cdn.kwai.net"

type xhttpReturn struct {
	option outbound.VlessOption
	target netip.AddrPort
}

// Only copy authentication and the supported XHTTP settings. B must be
// dialled directly, without inheriting the uplink's proxy chain.
func parseXReturn(node, o map[string]any) (*xhttpReturn, error) {
	if mode, ok := o["transport"]; ok && mode != "udp" && mode != "xhttp" {
		return nil, errors.New("不支持旧版 TCP 回程")
	}
	if o["transport"] != "xhttp" {
		return nil, nil
	}
	port, _ := o["relay-port"].(int)
	if port == 0 {
		port = 58800
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("relay-port 无效")
	}
	dst := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.2"), uint16(port))
	uuid, _ := node["uuid"].(string)
	fp, _ := node["client-fingerprint"].(string)
	r, _ := node["reality-opts"].(map[string]any)
	pub, _ := r["public-key"].(string)
	sid, _ := r["short-id"].(string)
	x, _ := node["xhttp-opts"].(map[string]any)
	path, _ := x["path"].(string)
	host, _ := x["host"].(string)
	mode, _ := x["mode"].(string)
	reality := outbound.RealityOptions{PublicKey: pub, ShortID: sid}
	if _, e := reality.Parse(); e != nil || node["type"] != "vless" || node["network"] != "xhttp" || node["tls"] != true || node["servername"] != returnSNI || pub == "" || uuid == "" || fp == "" || path == "" || mode != "auto" || x["download-settings"] != nil {
		return nil, errors.New("回程复用需要 VLESS、REALITY、固定 SNI、指纹及 XHTTP auto 路径")
	}
	return &xhttpReturn{option: outbound.VlessOption{Name: "xtun-return", Port: port, UUID: uuid, Network: "xhttp", TLS: true, ServerName: returnSNI, ClientFingerprint: fp, RealityOpts: reality, XHTTPOpts: outbound.XHTTPOptions{Path: path, Host: host, Mode: mode}}, target: dst}, nil
}

// B has already been resolved by the split adapter. Re-resolving it via
// Mihomo's DNS policy would reject an IPv6 literal on IPv4-only DNS profiles.
type returnEndpoint struct{ addr netip.AddrPort }

func (d returnEndpoint) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if network != "tcp" || address != d.addr.String() {
		return nil, errors.New("unexpected return endpoint")
	}
	return (&net.Dialer{}).DialContext(ctx, network, address)
}
func (returnEndpoint) ListenPacket(context.Context, string, string, netip.AddrPort) (net.PacketConn, error) {
	return nil, errors.New("XHTTP return requires TCP")
}

// Independent clients keep separate HTTP connection pools for each slot.
func (v *xhttpReturn) dialer(ip netip.Addr) (link.LaneDial, func(), error) {
	opt := v.option
	opt.Server = ip.String()
	opt.DialerForAPI = returnEndpoint{netip.AddrPortFrom(ip, uint16(opt.Port))}
	var pool [link.Lanes]*outbound.Vless
	closeAll := func() {
		for _, p := range pool {
			if p != nil {
				p.Close()
			}
		}
	}
	for i := range pool {
		p, e := outbound.NewVless(opt)
		if e != nil {
			closeAll()
			return nil, nil, e
		}
		pool[i] = p
	}
	return func(ctx context.Context, slot byte) (net.Conn, error) {
		return pool[slot].DialContext(ctx, &C.Metadata{NetWork: C.TCP, DstIP: v.target.Addr(), DstPort: v.target.Port()})
	}, closeAll, nil
}
