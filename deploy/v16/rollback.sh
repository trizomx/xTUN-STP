#!/bin/sh
set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
[ "$(id -u)" = 0 ] || exit 1
state=/var/lib/xtun-16
bin=/usr/local/bin/xtund-p3
cd "$state"
sha256sum -c SHA256SUMS
install -m755 previous "$bin.new16"
mv -f "$bin.new16" "$bin"
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
pid=$(systemctl show -p MainPID --value xtund)
cmp previous "/proc/$pid/exe"
rm previous SHA256SUMS
cd /
rmdir "$state"
echo "已恢复 1.6 升级前的服务。"
