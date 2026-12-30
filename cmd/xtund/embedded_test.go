package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/netip"
	"os"
	"testing"
)

func TestPublicTarget(t *testing.T) {
	local := map[netip.Addr]bool{netip.MustParseAddr("8.8.4.4"): true}
	for _, ip := range []string{"127.0.0.1", "169.254.169.254", "172.16.0.5", "10.0.0.1", "100.64.0.8", "198.18.0.3", "192.168.1.1", "::1", "::ffff:8.8.8.8", "8.8.4.4", "0.0.0.1", "224.0.0.1"} {
		if publicTarget(netip.AddrPortFrom(netip.MustParseAddr(ip), 53), local) {
			t.Fatal(ip)
		}
	}
	if !publicTarget(netip.MustParseAddrPort("1.1.1.1:53"), local) {
		t.Fatal("public DNS blocked")
	}
}
func TestEmbeddedReconnect(t *testing.T) {
	old := wgSettings
	defer func() { wgSettings = old }()
	key := func() string { b := make([]byte, 32); rand.Read(b); return base64.StdEncoding.EncodeToString(b) }
	f := t.TempDir() + "/wg.json"
	if e := os.WriteFile(f, []byte(fmt.Sprintf(`{"secretKey":%q,"publicKey":%q}`, key(), key())), 0600); e != nil {
		t.Fatal(e)
	}
	if e := loadEmbedded(f); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 8; i++ {
		w, e := openBackend()
		if e != nil {
			t.Fatal(e)
		}
		w.Close()
		w.Close()
	}
	if len(embeddedSlots) != 0 {
		t.Fatal("session leak")
	}
}
