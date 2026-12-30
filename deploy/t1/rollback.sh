#!/bin/sh
set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
[ "$(id -u)" = 0 ] || exit 1
state=/var/lib/xtun-t1
bin=/usr/local/bin/xtund-p3
cd "$state"
sha256sum -c SHA256SUMS
install -m755 previous "$bin.newt1"
mv -f "$bin.newt1" "$bin"
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
pid=$(systemctl show -p MainPID --value xtund)
cmp previous "/proc/$pid/exe"
rm previous SHA256SUMS
cd /
rmdir "$state"
echo "已恢复 xhttp6-t1 升级前的服务。"
