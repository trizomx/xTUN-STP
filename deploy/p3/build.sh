#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
name=xtund-p3-debian-amd64.tar.gz
mkdir -p dist
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
d=$tmp/xtund-p3
mkdir -p "$d/licenses"
cp deploy/p3/{install.sh,rollback.sh,import.py,README.md,90-xtun-p3.conf} "$d/"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -ldflags="-s -w" -o "$d/xtund-p3" ./cmd/xtund
go version -m "$d/xtund-p3" | grep -E '^[[:space:]]+(mod|dep)' > "$d/modules.txt"
while read -r kind mod version _; do
  [[ $kind == dep ]] || continue
  src=$(go list -m -f '{{.Dir}}' "$mod")
  cp "$src/LICENSE" "$d/licenses/${mod##*/}@$version.txt"
done < "$d/modules.txt"
cp "$(go env GOROOT)/LICENSE" "$d/licenses/go.txt"
(cd "$d"; sha256sum xtund-p3 *.sh *.py *.conf README.md modules.txt licenses/* > SHA256SUMS)
tar czf "dist/$name" -C "$tmp" xtund-p3
sha256sum "dist/$name"
