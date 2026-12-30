#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
out=dist/t1ss
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
d=$tmp/xtund-xhttp6-t1-ss
mkdir -p "$d/licenses"
cp deploy/t1ss/{install.sh,rollback.sh,README.md} "$d/"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -ldflags="-s -w" -o "$d/xtund-t1ss" ./cmd/xtund
go version -m "$d/xtund-t1ss" | grep -E '^[[:space:]]+(mod|dep)' > "$d/modules.txt"
while read -r kind mod version _; do
  [[ $kind == dep ]] || continue
  src=$(go list -m -f '{{.Dir}}' "$mod")
  case "$mod" in
    github.com/metacubex/chacha) cat "$src"/*/LICENSE > "$d/licenses/chacha@$version.txt";;
    gitlab.com/yawning/bsaes.git) cp "$src/LICENSE.txt" "$d/licenses/bsaes@$version.txt";;
    *) cp "$src/LICENSE" "$d/licenses/${mod##*/}@$version.txt";;
  esac
done < "$d/modules.txt"
cp "$(go env GOROOT)/LICENSE" "$d/licenses/go.txt"
(cd "$d"; sha256sum xtund-t1ss *.sh README.md modules.txt licenses/* > SHA256SUMS)
tar -czf "$out/xtund-xhttp6-t1-ss-debian-amd64.tar.gz" -C "$tmp" xtund-xhttp6-t1-ss
