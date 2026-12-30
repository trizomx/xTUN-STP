#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
: "${LAB:?}" "${REAL_XRAY:?}"
export GOMAXPROCS=2 AUDIT_UP=7 DELAY=20 RATE=150 BIG=0 XRBUF=1 WGBUF=1
export XTUN_TEST_XRAY="$(realpath ../buffers/local-xray.py)" XTUN_TEST_RELAY="$LAB/relay"
printf 'pair,cap,frames,calls,largest,queue_sample_peak,'
head -1 ../results.csv
pair=0
for order in '1 32' '32 1' '32 1' '1 32'; do
 pair=$((pair+1))
 for n in $order; do
  log="$LAB/batch-$pair-$n.log"
  WG_BATCH=$n "$LAB/batch" -test.run='^TestXTunLoop$/IPv6' -test.v -test.timeout=35s >"$log" 2>&1 || { tail "$log" >&2; exit 1; }
  grep '^ROW,' "$log" | sed "s/^ROW,/$pair,/"
 done
done
