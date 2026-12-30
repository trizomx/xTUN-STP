// Offline subscription inspection by default. VPN mode requires a TUN descriptor from the Android service.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/log"
	"github.com/sirupsen/logrus"
	"go.yaml.in/yaml/v3"
	"io"
	"os"
	"strings"
)

type node struct {
	Name     string
	Type     string
	Via      string
	Download string
	Return   string
	Fallback bool
}
type report struct {
	Rules                  bool
	Groups, BuiltinGroups  []group
	RuleList, BuiltinRules []string
	RuleCount              int
	Nodes                  []node
	Error                  string
}

func inspect(data []byte) (r report) {
	defer func() {
		if recover() != nil {
			r = report{Error: "节点解析失败"}
		}
	}()
	var doc struct {
		Policy        policy           `yaml:",inline"`
		RuleProviders map[string]any   `yaml:"rule-providers"`
		Nodes         []map[string]any `yaml:"proxies"`
		Providers     map[string]any   `yaml:"proxy-providers"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if decoder.Decode(&doc) != nil || decoder.Decode(new(yaml.Node)) != io.EOF {
		return report{Error: "YAML 格式错误，请检查缩进和字段类型"}
	}
	defer func() {
		if r.Error == "" {
			r.describe(doc.Policy)
		}
	}()
	if len(doc.Providers) > 0 {
		return report{Error: "仅支持内联 proxies，请选择完整的 YAML 订阅"}
	}
	if len(doc.Nodes) == 0 || len(doc.Nodes) > 512 {
		return report{Error: "请选择含 1 至 512 个内联节点的配置"}
	}
	var extended bool
	seen := map[string]bool{}
	for i, m := range doc.Nodes {
		name, _ := m["name"].(string)
		kind, _ := m["type"].(string)
		if name == "" || len(name) > 256 || seen[name] {
			return report{Error: fmt.Sprintf("proxies[%d].name 缺失、重复或过长", i)}
		}
		seen[name] = true
		if _, present := m["xtun-opts"]; present {
			extended = true
		}
		// Limit the offline inspector to protocols with no external provider startup.
		switch kind {
		case "ss", "vless", "vmess", "trojan", "ssh", "wireguard", "socks5", "http":
		default:
			return report{Error: fmt.Sprintf("proxies[%d].type 暂不支持", i)}
		}
		if kind == "ssh" {
			if key, ok := m["private-key"]; ok {
				text, _ := key.(string)
				if !strings.Contains(text, "PRIVATE KEY") {
					return report{Error: fmt.Sprintf("proxies[%d] 不接受本地密钥路径", i)}
				}
			}
		}
		proxy, e := adapter.ParseProxy(m)
		if e != nil {
			return report{Error: fmt.Sprintf("proxies[%d] 的协议参数或凭据格式有误", i)}
		}
		proxy.Close()
		via, _ := m["dialer-proxy"].(string)
		if len(via) > 256 {
			return report{Error: fmt.Sprintf("proxies[%d].dialer-proxy 过长", i)}
		}
		r.Nodes = append(r.Nodes, node{Name: name, Type: kind, Via: via})
	}
	if !extended {
		return
	}
	links, err := adapter.XTunLinks(doc.Nodes)
	if err != nil {
		return report{Error: err.Error()}
	}
	for _, l := range links {
		r.Nodes[l.Upload].Download = r.Nodes[l.Download].Name
		r.Nodes[l.Upload].Fallback = l.Fallback
		if l.Return >= 0 {
			r.Nodes[l.Upload].Return = r.Nodes[l.Return].Name
		}
	}
	return
}
func main() {
	log.SetLevel(log.SILENT)
	logrus.SetOutput(io.Discard)
	out := os.Stdout
	if len(os.Args) > 1 && os.Args[1] == "vpn" {
		os.Stdout = os.Stderr
		vpn(out)
		return
	}
	os.Stdout = os.Stderr
	const limit = 1 << 20
	b, e := io.ReadAll(io.LimitReader(os.Stdin, limit+1))
	r := report{Error: "无法读取配置或超过 1 MiB"}
	if e == nil && len(b) <= limit {
		r = inspect(b)
	}
	json.NewEncoder(out).Encode(r)
}
