#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
d=$(mktemp -d)
trap 'rm -rf "$d"' EXIT
echo 'variant,burst,loss_pct,seed,original_missing,residual,under100ms,requests,fec,retry,wire_ratio'
for v in p3-bbr v16;do
 mkdir "$d/$v"
 if [ "$v" = p3-bbr ];then
 git archive e9a6469 internal/link | tar -x -C "$d/$v"
 else
 mkdir "$d/$v/internal"
 cp -r internal/link "$d/$v/internal/"
 fi
 cp go.mod go.sum "$d/$v/"
 cp labs/v16/loss.go.txt "$d/$v/internal/link/loss_test.go"
 (
 cd "$d/$v"
 sed -i 's/sent: time.Now()/sent: simulated/' internal/link/arq.go
 if [ "$v" = v16 ];then
 sed -i 's@// ORDER@rx.EnableOrdering()@;s@// DRAIN@receive(rx.FlushOrder(simulated))@' internal/link/loss_test.go
 fi
 VARIANT=$v go test -count=1 -v -run '^TestLoss16$' ./internal/link | sed -n 's/^ROW,//p'
 )
done
