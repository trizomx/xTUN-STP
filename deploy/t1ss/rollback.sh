#!/bin/sh
set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
[ "$(id -u)" = 0 ] || exit 1
state=/var/lib/xtun-t1ss
bin=/usr/local/bin/xtund-p3
drop=/etc/systemd/system/xtund.service.d/95-xtun-ss.conf
cd "$state"
sha256sum -c SHA256SUMS
if [ -e "$drop" ];then
 cmp "$drop" drop || { echo "SS 服务配置已修改，停止回滚"; exit 1; }
 rm "$drop"
fi
systemctl daemon-reload
install -m755 previous "$bin.newt1ss"
mv -f "$bin.newt1ss" "$bin"
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
pid=$(systemctl show -p MainPID --value xtund)
cmp previous "/proc/$pid/exe"
rm -f previous SHA256SUMS ss.conf drop
cd /
rmdir "$state"
echo "已恢复 xhttp6-t1-ss 升级前的服务。"
