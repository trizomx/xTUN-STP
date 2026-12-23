#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
umask 077
export GOMAXPROCS=2
bin=$(mktemp)
trap 'rm -f "$bin"' EXIT
go build -mod=readonly -o "$bin" .
if [ "$#" = 0 ];then
 set -- 'repair none 5' 'repair loss 5' 'tuned loss 5' 'repair cut 5' 'repair all 5' 'tuned loss 5' 'repair loss 5' 'repair none 5' 'repair loss 5' 'tuned loss 5' 'repair none 5'
fi
python3 xhttp.py "$bin" "$@"
