#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
out=dist/t1
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
d=$tmp/xtund-xhttp6-t1
mkdir -p "$d/licenses"
cp deploy/t1/{install.sh,rollback.sh,README.md} "$d/"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -ldflags="-s -w" -o "$d/xtund-t1" ./cmd/xtund
go version -m "$d/xtund-t1" | grep -E '^[[:space:]]+(mod|dep)' > "$d/modules.txt"
while read -r kind mod version _; do
  [[ $kind == dep ]] || continue
  src=$(go list -m -f '{{.Dir}}' "$mod")
  cp "$src/LICENSE" "$d/licenses/${mod##*/}@$version.txt"
done < "$d/modules.txt"
cp "$(go env GOROOT)/LICENSE" "$d/licenses/go.txt"
(cd "$d"; sha256sum xtund-t1 *.sh README.md modules.txt licenses/* > SHA256SUMS)
tar -czf "$out/xtund-xhttp6-t1-debian-amd64.tar.gz" -C "$tmp" xtund-xhttp6-t1
