package main

import (
	_ "embed"
	"github.com/metacubex/mihomo/config"
	"go.yaml.in/yaml/v3"
	"net/url"
	"strings"
)

//go:embed default.yaml
var defaults []byte

type group struct {
	Name    string
	Options []string
	Default string
}

func groups(items []map[string]any) (out []group) {
	for _, g := range items {
		name, _ := g["name"].(string)
		if g["type"] != "select" || g["hidden"] == true || name == "" {
			continue
		}
		members, _ := g["proxies"].([]any)
		selected, _ := g["default-selected"].(string)
		v := group{Name: name}
		for _, member := range members {
			if n, ok := member.(string); ok && n != "" {
				v.Options = append(v.Options, n)
				if v.Default == "" || n == selected {
					v.Default = n
				}
			}
		}
		if len(v.Options) > 0 {
			out = append(out, v)
		}
	}
	return
}

type policy struct {
	Rules  []string         `yaml:"rules"`
	Groups []map[string]any `yaml:"proxy-groups"`
}

func (r *report) describe(p policy) {
	var base policy
	yaml.Unmarshal(defaults, &base)
	r.BuiltinGroups = groups(base.Groups)
	r.BuiltinRules = base.Rules
	r.Groups = groups(p.Groups)
	r.Rules = len(p.Rules) > 0
	if len(p.Rules) == 1 && len(p.Groups) == 0 {
		for _, n := range r.Nodes {
			if strings.TrimSpace(p.Rules[0]) == "MATCH,"+n.Name {
				r.Rules = false
			}
		}
	}
	r.RuleCount = len(p.Rules)
	r.RuleList = p.Rules
	if len(r.RuleList) > 500 {
		r.RuleList = r.RuleList[:500]
	}
}

func providers(items map[string]map[string]any) bool {
	if len(items) > 64 {
		return false
	}
	for _, item := range items {
		switch item["type"] {
		case "inline":
		case "http":
			s, _ := item["url"].(string)
			u, e := url.Parse(s)
			if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
				return false
			}
			delete(item, "path")
			delete(item, "path-in-bundle")
			item["size-limit"] = 16 << 20
			if n, _ := item["interval"].(int); n < 300 {
				item["interval"] = 300
			}
		default:
			return false
		}
	}
	return true
}

func configure(raw, src *config.RawConfig, r report, mode, node string, choices map[string]string) (string, bool) {
	raw.GeodataMode = false
	if mode == "direct" {
		raw.Rule = []string{"MATCH,DIRECT"}
		return "", true
	}
	raw.Proxy = src.Proxy
	if mode == "rule" && r.Rules {
		if !providers(src.RuleProvider) {
			return "", false
		}
		raw.ProxyGroup = src.ProxyGroup
		raw.Rule, raw.SubRules, raw.RuleProvider = src.Rule, src.SubRules, src.RuleProvider
		raw.DNS, raw.Hosts, raw.Sniffer = src.DNS, src.Hosts, src.Sniffer
		node = ""
	} else {
		if node == "" {
			node = r.Nodes[0].Name
		}
		found := false
		for _, n := range r.Nodes {
			if n.Name == node {
				found = true
			}
		}
		if !found {
			return "", false
		}
		raw.ProxyGroup = []map[string]any{{"type": "select", "name": "XTUN-SELECTED", "proxies": []any{node}}}
		base, e := config.UnmarshalRawConfig(defaults)
		if e != nil {
			return "", false
		}
		raw.DNS = base.DNS
		raw.Hosts = src.Hosts
		if mode == "global" {
			raw.Rule = []string{"MATCH,XTUN-SELECTED"}
			raw.DNS.NameServerPolicy = nil
		} else {
			raw.ProxyGroup = append(raw.ProxyGroup, base.ProxyGroup...)
			raw.Rule = base.Rule
		}
	}
	for _, g := range raw.ProxyGroup {
		name, _ := g["name"].(string)
		if g["type"] != "select" || name == "XTUN-SELECTED" {
			continue
		}
		opts, _ := g["proxies"].([]any)
		for _, opt := range opts {
			if v := choices[name]; v != "" && opt == v {
				g["default-selected"] = v
			}
		}
		if name == "节点选择" && len(opts) > 0 && raw.Rule[len(raw.Rule)-1] == "MATCH,节点选择" {
			node, _ = opts[0].(string)
			if s, ok := g["default-selected"].(string); ok && s != "" {
				node = s
			}
		}
	}
	// A selected Shadowsocks exit can depend on an xTUN dialer.
	byName := indexNodes(r.Nodes)

	for i := 0; i < len(r.Nodes) && node != ""; i++ {
		n, exists := byName[node]
		if !exists || n.Download != "" || n.Via == "" {
			break
		}
		node = n.Via
	}
	return node, true
}

func indexNodes(nodes []node) map[string]node {
	m := make(map[string]node, len(nodes))
	for _, n := range nodes {
		m[n.Name] = n
	}
	return m
}
