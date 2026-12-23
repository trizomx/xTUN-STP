#!/bin/bash
set -eu
lab=$PWD/labs/window-audit
out=$(realpath "$1")
core=$(realpath "$2")
python3 "$lab/probe.py" "$out"
go build -overlay="$out/probe.json" -o "$out/server" ./cmd/xtund
cp "$lab/loop.go.in" "$out/bench.go"
printf '{"Replace":{"%s/adapter/xtun_loop_test.go":"%s/bench.go"}}' "$core" "$out" >"$out/client.json"
cd "$core"
go test -overlay="$out/client.json" -vet=off -tags with_gvisor -mod=readonly -c -o "$out/client" ./adapter
