package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreview(t *testing.T) {
	key := func() string { b := make([]byte, 32); rand.Read(b); return base64.StdEncoding.EncodeToString(b) }
	secret := key()
	in := fmt.Sprintf(`proxies:
- {name: A, type: vless, server: example.invalid, port: 443, uuid: "00000000-0000-4000-8000-000000000001", tls: true, xtun-opts: {download-proxy: B}}
- {name: B, type: wireguard, server: example.invalid, port: 51820, ip: 10.1.0.2, private-key: "%s", public-key: "%s", udp: true}
`, secret, key())
	r := inspect([]byte(in))
	if r.Error != "" || len(r.Nodes) != 2 || r.Nodes[0].Download != "B" || r.Nodes[0].Fallback {
		t.Fatal(r)
	}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), secret) {
		t.Fatal("leaked secret")
	}
	for _, bad := range []string{in + "\n---\nproxies: []", "", "proxies: [}", "proxy-providers: {x: {}}", strings.Replace(in, secret, "bad", 1)} {
		if inspect([]byte(bad)).Error == "" {
			t.Fatal("bad document accepted")
		}
	}
}

func TestFixtures(t *testing.T) {
	read := func(name string) string {
		b, e := os.ReadFile(filepath.Join(os.Getenv("XTUN_FIXTURES"), name+".example.yaml"))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	normal := inspect([]byte(read("standard")))
	if normal.Error != "" || len(normal.Nodes) != 1 || normal.Nodes[0].Download != "" {
		t.Fatal(normal)
	}
	mixed := read("xtun")
	if inspect([]byte(mixed)).Error == "" {
		t.Fatal("placeholder accepted")
	}
	for _, label := range []string{"CLIENT_PRIVATE", "SERVER_PUBLIC"} {
		b := make([]byte, 32)
		if _, e := rand.Read(b); e != nil {
			t.Fatal(e)
		}
		mixed = strings.ReplaceAll(mixed, "REPLACE_WITH_TEST_"+label+"_KEY", base64.StdEncoding.EncodeToString(b))
	}
	demo := inspect([]byte(mixed))
	if demo.Error != "" || len(demo.Nodes) != 3 || demo.Nodes[2] != normal.Nodes[0] || demo.Nodes[0].Download != "香港-WG" || !demo.Nodes[0].Fallback {
		t.Fatal(demo)
	}
}
