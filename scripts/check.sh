#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
go version
go vet ./...
go test -count=1 -v ./...
mkdir -p dist
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "dist/xtun-selftest-$arch" ./cmd/selftest
done
