#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
: "${LAB:?}" "${REAL_XRAY:?}"
export GOMAXPROCS=2 AUDIT_UP=7 DELAY=20 RATE=150 BIG=0 XRBUF=1 WGBUF=1 WG_BATCH=32
printf 'pair,mode,'
head -1 ../full-udp/batch/results.csv|cut -d, -f2-|sed 's/xray_udp_drops/source_socket_drops/'
pair=0
for order in 'internal external' 'external internal' 'internal external' 'external internal'; do
 pair=$((pair+1))
 for mode in $order;do
 if [[ $mode == internal ]]; then
 export XTUN_TEST_XRAY="$PWD/xhttp-only.py" XTUN_TEST_RELAY="$LAB/inprocess"
 else
 export XTUN_TEST_XRAY="$(realpath ../full-udp/buffers/local-xray.py)" XTUN_TEST_RELAY="$LAB/relay"
 fi
 log="$LAB/$pair-$mode.log"
 "$LAB/batch" -test.run='^TestXTunLoop$/IPv6' -test.v -test.timeout=35s >"$log" 2>&1 || { tail "$log" >&2; exit 1; }
 grep '^ROW,' "$log" | sed "s/^ROW,/$pair,$mode,/"
 done
done
