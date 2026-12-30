#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
bash deploy/p3/build.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tar -xzf dist/xtund-p3-debian-amd64.tar.gz -C "$tmp"
d=$tmp/xtund-p3-bbr
mv "$tmp/xtund-p3" "$d"
rm "$d/90-xtun-p3.conf" "$d/import.py"
cp deploy/p3-bbr/{host.sh,install.sh,rollback.sh,README.md,xtun-p3-bbr.service} "$d/"
(cd "$d"; sha256sum xtund-p3 *.sh *.service README.md modules.txt licenses/* > SHA256SUMS)
tar -czf dist/xtund-p3-bbr-debian-amd64.tar.gz -C "$tmp" xtund-p3-bbr
sha256sum dist/xtund-p3-bbr-debian-amd64.tar.gz
