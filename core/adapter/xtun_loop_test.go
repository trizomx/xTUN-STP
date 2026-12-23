package adapter

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	C "github.com/metacubex/mihomo/constant"
	"io"
	"net"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Optional local integration. Both daemons use temporary keys and loopback only.
func TestXTunLoop(t *testing.T) {
	xr, relay := os.Getenv("XTUN_TEST_XRAY"), os.Getenv("XTUN_TEST_RELAY")
	if xr == "" || relay == "" {
		t.Skip("set XTUN_TEST_XRAY and XTUN_TEST_RELAY")
	}
	for _, family := range []string{"4", "6"} {
		t.Run("IPv"+family, func(t *testing.T) { testReturnFamily(t, xr, relay, family) })
	}
}
func testReturnFamily(t *testing.T, xr, relay, family string) {
	host := "::1"
	if family == "4" {
		host = "127.0.0.3"
	}
	dir := t.TempDir()
	start := func(exe string, args ...string) {
		cmd := exec.Command(exe, args...)
		cmd.Dir = dir
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	}
	free := func() int {
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	port, xh := free(), free()
	for xh == port {
		xh = free()
	}
	u, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	wg := u.LocalAddr().(*net.UDPAddr).Port
	u.Close()
	client, _ := ecdh.X25519().GenerateKey(rand.Reader)
	server, _ := ecdh.X25519().GenerateKey(rand.Reader)
	enc := base64.StdEncoding.EncodeToString
	const uuid = "00000000-0000-4000-8000-000000000001"
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	// A local TLS target for REALITY. The fixed SNI never needs public DNS.
	target := httptest.NewUnstartedServer(nil)
	target.EnableHTTP2 = true
	target.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	target.StartTLS()
	defer target.Close()
	realityKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw := base64.RawURLEncoding.EncodeToString
	conf := fmt.Sprintf(`{"inbounds":[
 {"listen":"127.0.0.1","port":%d,"protocol":"wireguard","settings":{"secretKey":"%s","peers":[{"publicKey":"%s","allowedIPs":["10.0.0.2/32"]}]}},
 {"listen":"127.0.0.1","port":%d,"protocol":"vless","settings":{"clients":[{"id":"%s"}],"decryption":"none"},"streamSettings":{"network":"xhttp","security":"reality","realitySettings":{"dest":"%s","serverNames":["%s"],"privateKey":"%s","shortIds":["12345678"]},"xhttpSettings":{"path":"/download"}}}
 ],"outbounds":[{"protocol":"freedom","tag":"local"},{"protocol":"freedom","tag":"echo","settings":{"redirect":"127.0.0.1:%d"}}],"routing":{"rules":[{"type":"field","ip":["192.0.2.1/32"],"outboundTag":"echo"}]}}`, wg, enc(server.Bytes()), enc(client.PublicKey().Bytes()), xh, uuid, target.Listener.Addr().String(), returnSNI, raw(realityKey.Bytes()), l.Addr().(*net.TCPAddr).Port)
	if e := os.WriteFile(dir+"/config.json", []byte(conf), 0600); e != nil {
		t.Fatal(e)
	}
	start(xr, "run", "-c", "config.json")
	pem := dir + "/id.pem"
	pin, e := exec.Command(relay, "-identity", pem, "-print-pin").Output()
	if e != nil {
		t.Fatal(e)
	}
	down := net.JoinHostPort(host, fmt.Sprint(port))
	start(relay, "-identity", pem, "-listen", fmt.Sprintf("127.0.0.1:%d", port), "-udp", down, "-wg", fmt.Sprintf("127.0.0.1:%d", wg))
	for _, address := range []string{fmt.Sprintf("127.0.0.1:%d", xh), fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("127.0.0.2:%d", port)} {
		deadline := time.Now().Add(5 * time.Second)
		for {
			c, err := net.DialTimeout("tcp", address, 200*time.Millisecond)
			if err == nil {
				c.Close()
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("local test listener did not start", err)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	}()
	// B is a separate IPv4 or IPv6 TCP forward to the same IPv4 inbound used by A.
	bridge, err := net.Listen("tcp"+family, down)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	go func() {
		for {
			from, e := bridge.Accept()
			if e != nil {
				return
			}
			go func(from net.Conn) {
				defer from.Close()
				to, e := net.Dial("tcp4", fmt.Sprintf("127.0.0.1:%d", xh))
				if e != nil {
					return
				}
				defer to.Close()
				go func() { io.Copy(to, from); to.Close() }()
				io.Copy(from, to)
			}(from)
		}
	}()
	for _, mode := range []string{"udp", "xhttp"} {
		t.Run(mode, func(t *testing.T) {
			node := map[string]any{"type": "vless", "name": "test", "server": "127.0.0.1", "port": xh, "uuid": uuid, "network": "xhttp", "xhttp-opts": map[string]any{"path": "/download", "mode": "auto"}, "xtun-opts": map[string]any{"upload-server": "127.0.0.1", "relay-port": port, "cert-sha256": strings.TrimSpace(string(pin)), "transport": mode, "fallback": false}}
			node["tls"] = true
			node["servername"] = returnSNI
			node["client-fingerprint"] = "firefox"
			node["reality-opts"] = map[string]any{"public-key": raw(realityKey.PublicKey().Bytes()), "short-id": "12345678"}
			peer := map[string]any{"type": "wireguard", "name": "wg", "ip": "10.0.0.2", "server": host, "port": wg, "private-key": enc(client.Bytes()), "public-key": enc(server.PublicKey().Bytes()), "allowed-ips": []any{"0.0.0.0/0", "::/0"}}
			base, e := ParseProxy(node)
			if e != nil {
				t.Fatal(e)
			}
			proxy, e := NewXTunProxy(base, node, peer)
			if e != nil {
				t.Fatal(e)
			}
			defer proxy.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			s := proxy.Adapter().(*splitProxy)
			if e = s.Warm(ctx); e != nil {
				t.Fatal(e)
			}
			if mode != "udp" {
				want := "XHTTP" + family + "_6"
				until := time.Now().Add(5 * time.Second)
				for s.bind.status() != want && time.Now().Before(until) {
					time.Sleep(50 * time.Millisecond)
				}
				if s.bind.status() != want {
					t.Fatal(s.bind.status())
				}
			}

			c, e := proxy.DialContext(ctx, &C.Metadata{NetWork: C.TCP, DstIP: netip.MustParseAddr("192.0.2.1"), DstPort: uint16(l.Addr().(*net.TCPAddr).Port)})
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(8 * time.Second))
			msg := make([]byte, 64<<10)
			rand.Read(msg)
			if _, e = c.Write(msg); e != nil {
				t.Fatal(e)
			}
			b := make([]byte, len(msg))
			if _, e = io.ReadFull(c, b); e != nil || !bytes.Equal(msg, b) {
				t.Fatal("echo", e)
			}
		})
	}
}
