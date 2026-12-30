#!/bin/sh
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] && [ -x /usr/local/bin/xtund ] && [ -s /etc/xtun/identity.pem ]
drop=/etc/systemd/system/xtund.service.d/90-xtun-p3.conf
cmp -s "$drop" 90-xtun-p3.conf || { echo "P3 配置不存在或已修改，停止。"; exit 1; }
rm "$drop"
systemctl daemon-reload
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
pid=$(systemctl show -p MainPID --value xtund)
[ "$(readlink "/proc/$pid/exe")" = /usr/local/bin/xtund ]
rm -f /etc/xtun/p3.json /usr/local/bin/xtund-p3
echo "已恢复原版，已删除 P3 凭据和程序。"
