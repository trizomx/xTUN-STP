#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
: "${XTUN_TEST_XRAY:?Set XTUN_TEST_XRAY to a local Xray executable}"
export XTUN_TEST_XRAY=$(realpath "$XTUN_TEST_XRAY")
test -x "$XTUN_TEST_XRAY"
archive=$root/dist/mihomo.tgz
echo "d30a404516000f336457e2e06af3b810b9296795e8ec5ff108da38fbb18b5715  $archive" | sha256sum -c -
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
export XTUN_TEST_RELAY=$stage/xtund
go build -o "$XTUN_TEST_RELAY" ./cmd/xtund
tar -xzf "$archive" -C "$stage" --strip-components=1
cp core/adapter/*.go "$stage/adapter/"
cp core/outbound/*.go "$stage/adapter/outbound/"
cp -r internal/link "$stage/internal/"
cp labs/full-udp/client.go.txt "$stage/adapter/xtun_loop_test.go"
cd "$stage"
python3 "$root/scripts/overlay.py"
go test -vet=off -tags with_gvisor -mod=readonly -c -o "$stage/client" ./adapter
export GOMAXPROCS=2 AUDIT_UP=7 DELAY=20 BIG=0
for rate in 50 100 150 200 200 150 100 50; do
 RATE=$rate ./client -test.run='^TestXTunLoop$/IPv6' -test.v -test.timeout=35s
done
export GOMAXPROCS=1
for rate in 100 150 200 150; do
 RATE=$rate ./client -test.run='^TestXTunLoop$/IPv6' -test.v -test.timeout=35s
done
