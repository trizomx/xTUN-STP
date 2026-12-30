#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
out=dist/v1.6
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
d=$tmp/xtund-1.6
mkdir -p "$d/licenses"
cp deploy/v16/{install.sh,rollback.sh,README.md} "$d/"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -ldflags="-s -w" -o "$d/xtund-16" ./cmd/xtund
go version -m "$d/xtund-16" | grep -E '^[[:space:]]+(mod|dep)' > "$d/modules.txt"
while read -r kind mod version _; do
  [[ $kind == dep ]] || continue
  src=$(go list -m -f '{{.Dir}}' "$mod")
  cp "$src/LICENSE" "$d/licenses/${mod##*/}@$version.txt"
done < "$d/modules.txt"
cp "$(go env GOROOT)/LICENSE" "$d/licenses/go.txt"
(cd "$d"; sha256sum xtund-16 *.sh README.md modules.txt licenses/* > SHA256SUMS)
tar -czf "$out/xtund-1.6.0-debian-amd64.tar.gz" -C "$tmp" xtund-1.6
