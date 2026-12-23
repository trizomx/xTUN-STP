#!/usr/bin/env bash
# Extract only the staging steps from the pinned core build, then build both probes.
set -euo pipefail
cd "$(dirname "$0")/../.."
out=$(mktemp -d "$PWD/dist/audit.XXXXXXXX")
stage="$out/core"
archive="$PWD/dist/mihomo.tgz"
mkdir "$stage"
echo "d30a404516000f336457e2e06af3b810b9296795e8ec5ff108da38fbb18b5715  $archive" | sha256sum -c -
tar -xzf "$archive" -C "$stage" --strip-components=1
cp core/adapter/*.go "$stage/adapter/"
cp -r core/inspect "$stage/xtuninspect"
cp core/outbound/*.go "$stage/adapter/outbound/"
mkdir -p "$stage/internal"
cp -r internal/link "$stage/internal/"
root=$PWD
(cd "$stage"; python3 "$root/scripts/overlay.py")
bash labs/window-audit/build.sh "$out" "$stage"
echo "$out"
