package adapter

import (
	"encoding/base64"
	"reflect"
	"testing"
)

func TestXTunLinks(t *testing.T) {
	if links, e := XTunLinks([]map[string]any{{"name": "a", "type": "ss", "dialer-proxy": "group"}}); e != nil || links != nil {
		t.Fatal("ordinary branch")
	}
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	for _, name := range []string{"valid", "default", "tcp", "badtransport", "tcpfec", "tcpfallback", "null", "self", "wrong", "missing", "duplicate", "fallback", "unknown", "cycle", "recursive", "key"} {
		t.Run(name, func(t *testing.T) {
			opts := map[string]any{"download-proxy": "down", "fallback": true}
			nodes := []map[string]any{
				{"name": "a", "type": "ss", "dialer-proxy": "jump", "xtun-opts": opts},
				{"name": "jump", "type": "ssh"},
				{"name": "down", "type": "wireguard", "server": "example.invalid", "port": 51820, "private-key": key, "public-key": key}}
			switch name {
			case "tcp", "badtransport", "tcpfec", "tcpfallback":
				opts["transport"] = "tcp"
				opts["fallback"] = name == "tcpfallback"
				if name == "badtransport" {
					opts["transport"] = "auto"
				}
				if name == "tcpfec" {
					opts["fec"] = map[string]any{}
				}
			case "default":
				delete(opts, "fallback")
			case "null":
				nodes[0]["xtun-opts"] = nil
			case "self":
				opts["download-proxy"] = "a"
			case "wrong":
				opts["download-proxy"] = "jump"
			case "missing":
				delete(opts, "download-proxy")
			case "duplicate":
				nodes[1]["name"] = "a"
			case "fallback":
				opts["fallback"] = "true"
			case "unknown":
				opts["extra"] = 1
			case "cycle":
				nodes[1]["dialer-proxy"] = "a"
			case "recursive":
				nodes[2]["xtun-opts"] = opts
			case "key":
				nodes[2]["private-key"] = "bad"
			}
			links, e := XTunLinks(nodes)
			if name == "valid" || name == "default" {
				if e != nil || !reflect.DeepEqual(links, []XTunLink{{0, 2, name == "valid"}}) {
					t.Fatal(e, links)
				}
			} else if e == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestXHTTPReturn(t *testing.T) {
	o := map[string]any{"transport": "udp"}
	if r, e := parseXReturn(nil, o); r != nil || e != nil {
		t.Fatal("unexpected enabled return")
	}
	node := map[string]any{"type": "vless", "uuid": "00000000-0000-4000-8000-000000000001", "tls": true, "servername": returnSNI, "client-fingerprint": "firefox", "network": "xhttp", "xhttp-opts": map[string]any{"path": "/download", "mode": "auto"}, "reality-opts": map[string]any{"public-key": base64.RawURLEncoding.EncodeToString(make([]byte, 32))}}
	o["transport"] = "xhttp"
	o["relay-port"] = 58800
	if _, e := parseXReturn(node, o); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		m   map[string]any
		k   string
		bad any
	}{{node, "servername", "wrong.invalid"}, {node, "tls", false}, {node, "reality-opts", nil}, {o, "relay-port", 65536}} {
		old := tc.m[tc.k]
		tc.m[tc.k] = tc.bad
		if _, e := parseXReturn(node, o); e == nil {
			t.Fatal(tc.k)
		}
		tc.m[tc.k] = old
	}
}
