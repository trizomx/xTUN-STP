#!/usr/bin/env bash
# Build our adapter extension in an isolated copy of the pinned Mihomo tree.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$PWD"
ref=af0c8cd6fe314e01cad8bb6bfbe3df717262a1a0
archive="$root/dist/mihomo.tgz"
mkdir -p dist
if [[ ! -s "$archive" ]]; then
  curl -fsSL --retry 3 "https://codeload.github.com/MetaCubeX/mihomo/tar.gz/$ref" -o "$archive.part"
  mv "$archive.part" "$archive"
fi
echo "d30a404516000f336457e2e06af3b810b9296795e8ec5ff108da38fbb18b5715  $archive" | sha256sum -c -
stage=$(mktemp -d "$root/dist/build.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
tar -xzf "$archive" -C "$stage" --strip-components=1
cp core/adapter/*.go "$stage/adapter/"
cp -r core/inspect "$stage/xtuninspect"
cd "$stage"
cp "$root"/core/outbound/*.go adapter/outbound/
mkdir -p internal
cp -r "$root/internal/link" internal/
python3 "$root/scripts/overlay.py"
flags=(-tags with_gvisor -mod=readonly)
case "${1:-all}" in
  test|all)
    export XTUN_FIXTURES="$root/configs"
    go test "${flags[@]}" -count=1 ./adapter ./xtuninspect
    go build "${flags[@]}" -ldflags="-s -w -X github.com/metacubex/mihomo/constant.Version=v1.19.35" -o "$root/dist/inspect" ./xtuninspect
    ;;
  android) ;;
  *) exit 2 ;;
esac
if [[ ${1:-all} != test ]]; then
  out="$root/dist/jni/arm64-v8a"
  mkdir -p "$out" "$root/dist/assets"
  CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build "${flags[@]}" -ldflags="-s -w -X github.com/metacubex/mihomo/constant.Version=v1.19.35" -o "$out/libxtun.so" ./xtuninspect
  mkdir -p "$root/dist/demo"
  cp "$root/configs/xtun.example.yaml" "$root/dist/demo/"
  cp LICENSE "$root/dist/assets/Mihomo-LICENSE.txt"
fi
