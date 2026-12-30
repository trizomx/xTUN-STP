#!/bin/sh
set -eu
cd "$(dirname "$0")"
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
fail(){ echo "$*" >&2; exit 1; }
bin=/usr/local/bin/xtund-p3
state=/var/lib/xtun-16
[ "$(id -u)" = 0 ] && [ "$(uname -m)" = x86_64 ] || fail "需要 Debian amd64 root"
sha256sum -c SHA256SUMS >/dev/null
systemctl is-active --quiet xtund || fail "xtund 未运行"
pid=$(systemctl show -p MainPID --value xtund)
[ "$(readlink "/proc/$pid/exe")" = "$bin" ] && [ -s /etc/xtun/p3.json ] && [ -s /etc/xtun/identity.pem ] || fail "需要已运行的 P3 或 P3 BBR，保留旧服务与原证书"
if [ "${1:-}" = --status ];then
 cmp ./xtund-16 "/proc/$pid/exe" || fail "运行中的程序不是本包版本"
 echo "xtund 1.6.0 已运行"
 if [ -f /var/lib/xtun-p3-bbr/host.sh ];then sh /var/lib/xtun-p3-bbr/host.sh verify;fi
 exit 0
fi
[ ! -e "$state" ] || fail "已有 1.6 备份，请检查 --status 或先回滚"
./xtund-16 -embedded-config /etc/xtun/p3.json -check-embedded
./xtund-16 -identity /etc/xtun/identity.pem -print-pin >/dev/null
echo "预检通过"
[ "${1:-}" != --check ] || exit 0
[ "$#" = 0 ] || fail "仅支持 --check、--status 或无参数"
mkdir -m700 "$state"
trap 'rm -f "$state/previous" "$state/SHA256SUMS"; rmdir "$state"' EXIT
install -m755 "$bin" "$state/previous"
(cd "$state"; sha256sum previous >SHA256SUMS)
recover(){
 trap - EXIT HUP INT TERM
 echo "启动检查失败，尝试恢复原服务"
 sh rollback.sh
 exit 1
}
trap recover EXIT
trap 'exit 1' HUP INT TERM
install -m755 xtund-16 "$bin.new16"
mv -f "$bin.new16" "$bin"
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
pid=$(systemctl show -p MainPID --value xtund)
cmp "/proc/$pid/exe" ./xtund-16
trap - EXIT HUP INT TERM
echo "xtund 1.6.0 升级完成，保留原有 BBR 和网卡队列配置。"
