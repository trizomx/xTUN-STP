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
	for _, name := range []string{"valid", "default", "null", "self", "wrong", "missing", "duplicate", "fallback", "unknown", "cycle", "recursive", "key"} {
		t.Run(name, func(t *testing.T) {
			opts := map[string]any{"download-proxy": "down", "fallback": true}
			nodes := []map[string]any{
				{"name": "a", "type": "ss", "dialer-proxy": "jump", "xtun-opts": opts},
				{"name": "jump", "type": "ssh"},
				{"name": "down", "type": "wireguard", "server": "example.invalid", "port": 51820, "private-key": key, "public-key": key}}
			switch name {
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
