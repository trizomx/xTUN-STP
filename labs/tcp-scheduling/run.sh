#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
umask 077
go test -mod=readonly -c -o fixed.test
trap 'rm -f -- fixed.test' EXIT
python3 run.py
