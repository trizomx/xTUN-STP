#!/bin/bash
set -u
cd /root/xtun-lab/impair
TAG=${TAG:-test}
FAMILY=${FAMILY:-4}
BO=${B_UP_LOSS:-0}
BD=${B_DOWN_LOSS:-0}
AO=${A_UP_LOSS:-0}
AD=${A_DOWN_LOSS:-0}
PF="$PWD/ports-$TAG"
OUT="$PWD/$TAG.out"
rm -f "$PF" "$OUT"
cleanup() {
  tc qdisc del dev lo root 2>/dev/null || true
  wait 2>/dev/null || true
}
trap cleanup EXIT INT TERM
ip addr add 192.0.2.1/32 dev lo 2>/dev/null || true
export PORT_FILE="$PF" XTUN_TEST_XRAY="$PWD/xray" XTUN_TEST_RELAY="$PWD/server-final" XTUN_EMBEDDED=1
export B_UP_MS=${B_UP_MS:-75} A_DELAY=${A_DELAY:-20} DELAY=${DELAY:-20} FLOWS=${FLOWS:-5} AUDIT_UP=${AUDIT_UP:-20} TCP_PENDING=${TCP_PENDING:-512} TCP_AGE=${TCP_AGE:-200}
RUN=()
if [ -n "${SYSTEMD_QUOTA:-}" ]; then
  RUN=(systemd-run --scope --quiet --collect -p "CPUQuota=${SYSTEMD_QUOTA}" --)
elif [ -n "${CPUSET:-}" ]; then
  RUN=(taskset -c "${CPUSET}")
fi
"${RUN[@]}" ./client-final2 -test.run="^TestXTunLoop\$/IPv$FAMILY" -test.v -test.timeout=${TEST_TIMEOUT:-38s} >"$OUT" 2>&1 &
CPID=$!
for i in $(seq 1 200); do [ -s "$PF" ] && break; sleep 0.05; done
if [ ! -s "$PF" ]; then
  echo "NO_PORTS tag=$TAG"
  tail -30 "$OUT"
  exit 1
fi
read HOST APORT BPORT < "$PF"
# default band (index 4 => class 1:5) is lossless; selected flows use 1:1..1:4
tc qdisc replace dev lo root handle 1: prio bands 5 priomap 4 4 4 4 4 4 4 4 4 4 4 4 4 4 4 4
tc qdisc replace dev lo parent 1:1 handle 10: netem loss "${BO}%"
tc qdisc replace dev lo parent 1:2 handle 20: netem loss "${BD}%"
tc qdisc replace dev lo parent 1:3 handle 30: netem loss "${AO}%"
tc qdisc replace dev lo parent 1:4 handle 40: netem loss "${AD}%"
# A path (IPv4, unique bridge port)
tc filter add dev lo parent 1: protocol ip prio 1 u32 match ip dport "$APORT" 0xffff flowid 1:3
tc filter add dev lo parent 1: protocol ip prio 2 u32 match ip sport "$APORT" 0xffff flowid 1:4
if [ "$FAMILY" = 4 ]; then
  tc filter add dev lo parent 1: protocol ip prio 3 u32 match ip dst 127.0.0.3/32 flowid 1:1
  tc filter add dev lo parent 1: protocol ip prio 4 u32 match ip src 127.0.0.3/32 flowid 1:2
else
  tc filter add dev lo parent 1: protocol ipv6 prio 3 u32 match ip6 dport "$BPORT" 0xffff flowid 1:1
  tc filter add dev lo parent 1: protocol ipv6 prio 4 u32 match ip6 sport "$BPORT" 0xffff flowid 1:2
fi
wait "$CPID"
RC=$?
grep -E "^RESULT|^--- (PASS|FAIL)|^PASS$|^FAIL$" "$OUT" | tail -8
echo "RC=$RC tag=$TAG family=$FAMILY BO=$BO BD=$BD AO=$AO AD=$AD cpuset=${CPUSET:-} quota=${SYSTEMD_QUOTA:-}"
exit "$RC"
