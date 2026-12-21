#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
dest=$(mktemp -d)
trap 'rm -f "$dest/bench"' EXIT
export GOMAXPROCS=2
go test ./...
go vet ./...
go build -o "$dest/bench" .
echo "$dest"
for order in 5243 3452 2534; do
  for ((k=0;k<4;k++)); do
    n=${order:k:1}
    echo "one fair$n 180" >> "$dest/drops.log"
    timeout 23 "$dest/bench" 150 one fair$n 180 2>>"$dest/drops.log" | tee -a "$dest/raw.csv"
  done
  echo 'none fair5 180' >> "$dest/drops.log"
  timeout 23 "$dest/bench" 150 none fair5 180 2>>"$dest/drops.log" | tee -a "$dest/raw.csv"
done
