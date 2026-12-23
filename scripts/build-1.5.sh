#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
out=dist/v1.5-alpha2
dir=$out/xtund-1.5-alpha2
mkdir -p "$dir"
if [[ ${1:-} != --package-only ]]; then
  for arch in amd64 arm64; do
    GOOS=linux GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$dir/xtund-$arch" ./cmd/xtund
  done
  gradle -p android :app:assembleDebug
fi
install -m 0644 android/app/build/outputs/apk/debug/app-debug.apk "$out/xTUN-1.5.0-alpha2-arm64.apk"
install -m 0755 scripts/{install-debian12,uninstall-debian12,upgrade-debian,rollback-debian}.sh "$dir/"
install -m 0644 scripts/xtund.service android/app/src/main/assets/FEC-LICENSES.txt docs/v1.5-alpha2.md "$dir/"
(
 cd "$dir"
 chmod 0755 xtund-amd64 xtund-arm64
 for f in *.sh; do sh -n "$f"; done
 sha256sum xtund-{amd64,arm64} *.sh xtund.service FEC-LICENSES.txt v1.5-alpha2.md > SHA256SUMS
 sha256sum -c --quiet SHA256SUMS
)
(
 cd "$out"
 tar -czf xtund-1.5-alpha2-debian.tar.gz xtund-1.5-alpha2
 sha256sum *.apk *.tar.gz > SHA256SUMS
)
