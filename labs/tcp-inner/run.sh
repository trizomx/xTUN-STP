#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export GOMAXPROCS=2
bin=$(mktemp)
trap 'rm -f "$bin"' EXIT
go build -mod=readonly -o "$bin" .
if [ "$#" = 0 ]; then
set -- 'fixed none 1' 'tuned none 1' 'fixed none 5' 'ordered none 5' 'tuned none 5' 'tuned loss 5' 'ordered loss 5' 'tuned cut 5' 'tuned all 5' 'tuned none 5' 'ordered none 5' 'ordered loss 5' 'tuned loss 5' 'ordered none 5' 'tuned none 5' 'tuned loss 5' 'ordered loss 5'
fi
for row in "$@";do
 read -r mode scenario streams <<< "$row"
 timeout 25 "$bin" "$mode" "$scenario" "$streams"
done
