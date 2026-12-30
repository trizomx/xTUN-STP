#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077
fail() { echo "$*" >&2; exit 1; }
[ "$(id -u)" = 0 ] && [ "$(uname -m)" = x86_64 ] || fail "需要在 C 的 Debian amd64 上使用 root。"
sha256sum -c SHA256SUMS
systemctl is-active --quiet xtund || fail "需要原 xtund 正在运行。"
[ -s /etc/xtun/identity.pem ] && [ -x /usr/local/bin/xtund ] || fail "缺少原版证书或 xtund。"
start=$(systemctl show -p ExecStart --value xtund)
case "$start" in
 *'argv[]=/usr/local/bin/xtund -identity /run/credentials/xtund.service/identity.pem -listen 127.0.0.1:58800 -udp :58800 -wg 127.0.0.1:45399 ;'*|*'argv[]=/usr/local/bin/xtund -identity %d/identity.pem -listen 127.0.0.1:58800 -udp :58800 -wg 127.0.0.1:45399 ;'*) ;;
 *) fail "启动参数与 1.5 alpha2 默认值不符，未修改。请检查 systemctl cat xtund。" ;;
esac
bin=/usr/local/bin/xtund-p3
key=/etc/xtun/p3.json
drop=/etc/systemd/system/xtund.service.d/90-xtun-p3.conf
for f in "$bin" "$key" "$drop"; do
 [ ! -e "$f" ] && [ ! -L "$f" ] || fail "已存在 $f，请先检查或回滚。"
done
tmp=$(mktemp -d /etc/xtun/.p3.XXXXXX)
cleanup() { rm -f "$tmp/p3.json"; rmdir "$tmp"; }
trap cleanup EXIT
python3 import.py "${XRAY_CONFIG:-/usr/local/x-ui/bin/config.json}" "$tmp/p3.json"
./xtund-p3 -embedded-config "$tmp/p3.json" -check-embedded
./xtund-p3 -identity /etc/xtun/identity.pem -print-pin >/dev/null
echo "预检通过。"
[ "${1:-}" != --check ] || exit 0
[ "$#" = 0 ] || fail "仅支持 --check 或无参数。"
recover() {
 trap - EXIT HUP INT TERM
 cleanup
 echo "安装失败，尝试恢复原版。"
 rm -f "$drop" "$bin" "$key"
 systemctl daemon-reload
 systemctl restart xtund
 exit 1
}
trap recover EXIT
trap 'exit 1' HUP INT TERM
install -m 0755 xtund-p3 "$bin"
install -m 0600 "$tmp/p3.json" "$key"
install -D -m 0644 90-xtun-p3.conf "$drop"
systemctl daemon-reload
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
pid=$(systemctl show -p MainPID --value xtund)
[ "$(readlink "/proc/$pid/exe")" = "$bin" ]
trap cleanup EXIT
trap - HUP INT TERM
echo "已启用内置 WG。手机断开重连，选择 UDP 节点。"
