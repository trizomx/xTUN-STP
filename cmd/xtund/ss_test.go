package main

import (
	"context"
	M "github.com/metacubex/sing/common/metadata"
	"net/netip"
	"strings"
	"testing"
)

func TestSSOnlyXtund(t *testing.T) {
	h := ssIngress{target: netip.MustParseAddrPort("127.0.0.1:58800")}
	for _, dst := range []string{"localhost:58800", "127.0.0.2:58800", "127.0.0.1:22", "[::1]:58800", "192.0.2.1:58800"} {
		if h.NewConnection(context.Background(), nil, M.Metadata{Destination: M.ParseSocksaddr(dst)}) == nil {
			t.Fatal(dst)
		}
	}
	a, err := newSSConfig()
	if err != nil {
		t.Fatal(err)
	}
	b, err := newSSConfig()
	if err != nil {
		t.Fatal(err)
	}
	x, y := strings.Fields(a), strings.Fields(b)
	if len(x) != 2 || len(y) != 2 || len(x[1]) != 32 || x[1] == y[1] || x[0] == "38492" {
		t.Fatal("invalid generation")
	}
}
