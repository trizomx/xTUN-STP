// Package adapter extends the pinned Mihomo adapter package at build time.
package adapter

import (
	"encoding/base64"
	"fmt"
	"github.com/metacubex/mihomo/internal/link"
	"strings"
)

// XTunLink holds indices within a single immutable subscription snapshot.
// Never reuse them after a provider refresh.
type XTunLink struct {
	Upload   int
	Download int
	Fallback bool
	Return   int // -1 uses the original uplink settings
}

func XTunLinks(nodes []map[string]any) ([]XTunLink, error) {
	var index map[string]int
	var links []XTunLink
	for i, node := range nodes {
		raw, enabled := node["xtun-opts"]
		if !enabled {
			continue
		}
		if index == nil {
			index = make(map[string]int, len(nodes))
			for j, n := range nodes {
				name, _ := n["name"].(string)
				if strings.TrimSpace(name) == "" {
					return nil, fmt.Errorf("proxies[%d].name 缺失", j)
				}
				if _, ok := index[name]; ok {
					return nil, fmt.Errorf("proxies[%d].name 重复", j)
				}
				index[name] = j
			}
		}
		path := fmt.Sprintf("proxies[%d].xtun-opts", i)
		opts, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s 应为映射", path)
		}
		ret := -1
		source := node
		if ref, has := opts["return-proxy"]; has {
			name, _ := ref.(string)
			j, found := index[name]
			if !found || j == i || opts["transport"] != "xhttp" {
				return nil, fmt.Errorf("%s.return-proxy 需要独立的 XHTTP 节点和 transport: xhttp", path)
			}
			source = nodes[j]
			host, _ := source["server"].(string)
			port, _ := source["port"].(int)
			_, chain := source["dialer-proxy"]
			_, nested := source["xtun-opts"]
			if chain || nested || strings.TrimSpace(host) == "" || port < 1 || port > 65535 {
				return nil, fmt.Errorf("%s.return-proxy 需要独立的直连回程节点", path)
			}
			ret = j
		}
		for key := range opts {
			switch key {
			case "download-proxy", "fallback", "return-proxy":
			case "token", "upload-server", "server-name":
				v, _ := opts[key].(string)
				if strings.TrimSpace(v) == "" || len(v) > 256 || (key == "token" && len(v) < 32) {
					return nil, fmt.Errorf("%s.%s 格式错误", path, key)
				}
			case "cert-sha256":
				if _, ok := parsePin(opts[key]); !ok {
					return nil, fmt.Errorf("%s.cert-sha256 需要 64 位十六进制证书指纹", path)
				}
			case "transport":
				if opts[key] != "udp" && opts[key] != "xhttp" {
					return nil, fmt.Errorf("%s.transport 应为 udp 或 xhttp", path)
				}
				if opts[key] == "xhttp" {
					if _, e := parseXReturn(source, opts); e != nil {
						return nil, fmt.Errorf("%s %w", path, e)
					}
					for _, k := range []string{"fec", "arq"} {
						if _, ok := opts[k]; ok {
							return nil, fmt.Errorf("%s XHTTP 模式请移除 %s", path, k)
						}
					}
					if opts["fallback"] == true {
						return nil, fmt.Errorf("%s XHTTP 实验模式需要关闭回退", path)
					}
				}
			case "arq":
				if _, ok := opts[key].(bool); !ok {
					return nil, fmt.Errorf("%s.arq 应为布尔值", path)
				}
			case "fec":
				if _, err := link.ParseOptions(opts[key]); err != nil {
					return nil, fmt.Errorf("%s.fec 参数无效", path)
				}
			case "relay-port":
				v, _ := opts[key].(int)
				if v < 1 || v > 65535 {
					return nil, fmt.Errorf("%s.relay-port 无效", path)
				}
			default:
				return nil, fmt.Errorf("%s 含未知字段", path)
			}
		}
		ref, _ := opts["download-proxy"].(string)
		j, ok := index[ref]
		if !ok || j == i || nodes[j]["type"] != "wireguard" {
			return nil, fmt.Errorf("%s.download-proxy 必须引用独立 WireGuard 节点", path)
		}
		wg := nodes[j]
		host, _ := wg["server"].(string)
		port, _ := wg["port"].(int)
		if strings.TrimSpace(host) == "" || port < 1 || port > 65535 {
			return nil, fmt.Errorf("proxies[%d] 下行地址或端口无效", j)
		}
		for _, k := range []string{"xtun-opts", "dialer-proxy", "peers", "reserved", "amnezia-wg-option"} {
			if _, ok := wg[k]; ok {
				return nil, fmt.Errorf("proxies[%d].%s 暂不支持用于直回下行", j, k)
			}
		}
		for _, k := range []string{"private-key", "public-key", "pre-shared-key"} {
			v, present := wg[k]
			if k == "pre-shared-key" && !present {
				continue
			}
			value, _ := v.(string)
			key, err := base64.StdEncoding.DecodeString(value)
			if err != nil || len(key) != 32 {
				return nil, fmt.Errorf("proxies[%d].%s 需要 32 字节的 Base64 密钥", j, k)
			}
		}
		fallback, valid := opts["fallback"].(bool)
		if _, has := opts["fallback"]; has && !valid {
			return nil, fmt.Errorf("%s.fallback 应为布尔值", path)
		}
		seen := map[int]bool{j: true, ret: true}
		for at := i; ; {
			if seen[at] {
				return nil, fmt.Errorf("%s 的拨号链存在环路或复用下行", path)
			}
			seen[at] = true
			next, has := nodes[at]["dialer-proxy"]
			if !has {
				break
			}
			name, _ := next.(string)
			target, ok := index[name]
			if !ok {
				return nil, fmt.Errorf("proxies[%d].dialer-proxy 仅支持内联节点", at)
			}
			if _, extended := nodes[target]["xtun-opts"]; extended {
				return nil, fmt.Errorf("proxies[%d].dialer-proxy 不支持嵌套扩展", at)
			}
			at = target
		}
		links = append(links, XTunLink{i, j, fallback, ret})
	}
	return links, nil
}
