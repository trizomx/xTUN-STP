#!/bin/bash
set -euo pipefail
: "${LAB:?}" "${REAL_XRAY:?}"
export GOMAXPROCS=2 AUDIT_UP=7 DELAY=20 RATE=150
export XTUN_TEST_XRAY="$(dirname "$(realpath "$0")")/local-xray.py" XTUN_TEST_RELAY="$LAB/relay"
round=0
for order in '000 100 010 110 111' '111 110 010 100 000' '010 111 000 110 100';do
 round=$((round+1))
 for opts in $order; do
 log="$LAB/$round-$opts.log"
 XRBUF=${opts:0:1} WGBUF=${opts:1:1} BIG=${opts:2:1} "$LAB/client" -test.run='^TestXTunLoop$/IPv6' -test.v -test.timeout=35s >"$log" 2>&1 || { tail "$log" >&2;exit 1; }
 grep '^ROW,' "$log"|sed "s/^ROW,/$round,b$opts,/"
 done
done
