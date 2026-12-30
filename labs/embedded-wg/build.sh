#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
: "${LAB:?}"
dir="$LAB/embedded"
mkdir "$dir"
cp labs/embedded-wg/embedded.go.txt "$dir/embedded.go"
cp cmd/xtund/{identity,tcp}.go "$dir/"
sed -e '1c// Local embedded WG experiment only.' -e 's/wg, e := net.DialUDP("udp", nil, backend)/wg, e := startEmbedded()/' -e '/udp, e = net.ListenUDP/i\ if !net.ParseIP(host).IsLoopback() || !d.IP.IsLoopback(){log.Fatal("loopback only")}' cmd/xtund/main.go > "$dir/main.go"
cp labs/wg-batch/go.{mod,sum} "$dir/"
cd "$dir"
go mod edit -module github.com/trizomx/xtun/labs/embedded-wg -require github.com/trizomx/xtun@v0.0.0 -replace github.com/trizomx/xtun="$root"
go build -mod=mod -o "$LAB/inprocess" .
