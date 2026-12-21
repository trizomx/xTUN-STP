#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export GOMAXPROCS=2
bin=$(mktemp)
trap 'rm -f "$bin"' EXIT
go build -o "$bin" .
for args in "$@"; do
 timeout 20 "$bin" $args 2>>results/drops.log | tee -a results/raw.csv
done
