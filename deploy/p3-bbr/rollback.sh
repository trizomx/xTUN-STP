#!/bin/sh
set -eu
cd "$(dirname "$0")"
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
state=/var/lib/xtun-p3-bbr
bin=/usr/local/bin/xtund-p3
unit=/etc/systemd/system/xtun-p3-bbr.service
[ "$(id -u)" = 0 ] && [ -x "$state/previous" ] || { echo "没有可恢复的 P3 备份"; exit 1; }
if [ -e "$state/host" ] && [ -f "$unit" ]; then
 cmp "$unit" xtun-p3-bbr.service
 systemctl disable --now xtun-p3-bbr.service
 rm "$unit"
 systemctl daemon-reload
fi
install -m755 "$state/previous" "$bin.bbr-new"
mv -f "$bin.bbr-new" "$bin"
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
if [ -e "$state/host" ];then sh "$state/host.sh" restore; fi
rm -f "$state/dev" "$state/cc" "$state/dq" "$state/rootq" "$state/qdisc-before.txt" "$state/host.sh" "$state/previous" "$state/host"
rmdir "$state"
echo "已恢复升级前的 P3。"
