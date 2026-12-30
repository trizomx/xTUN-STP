#!/bin/sh
set -eu
cd "$(dirname "$0")"
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
fail(){ echo "$*" >&2; exit 1; }
bin=/usr/local/bin/xtund-p3
state=/var/lib/xtun-t1
[ "$(id -u)" = 0 ] && [ "$(uname -m)" = x86_64 ] || fail "需要 Debian amd64 root"
sha256sum -c SHA256SUMS >/dev/null
systemctl is-active --quiet xtund || fail "xtund 未运行"
pid=$(systemctl show -p MainPID --value xtund)
[ "$(readlink "/proc/$pid/exe")" = "$bin" ] && [ -s /etc/xtun/p3.json ] && [ -s /etc/xtun/identity.pem ] || fail "需要已运行的 P3 或 P3 BBR，保留旧服务与原证书"
cmp "$bin" "/proc/$pid/exe" || fail "磁盘与运行版本不同，停止升级"
tr "\000" "\n" < "/proc/$pid/cmdline" | grep -Fxq -- "-embedded-config" || fail "运行中的 xtund 未启用内置 WG"
if tr "\000" "\n" < "/proc/$pid/cmdline" | grep -Eq "^--?tcp-(age|pending)(=|$)"; then fail "已有自定义窗口参数，请检查启动配置"; fi
if [ "${1:-}" = --status ];then
 cmp ./xtund-t1 "/proc/$pid/exe" || fail "运行中的程序不是本包版本"
 echo "xtund xhttp6-t1 已运行"
 if [ -f /var/lib/xtun-p3-bbr/host.sh ];then sh /var/lib/xtun-p3-bbr/host.sh verify;fi
 exit 0
fi
[ ! -e "$state" ] || fail "已有 xhttp6-t1 备份，请检查 --status 或先回滚"
./xtund-t1 -embedded-config /etc/xtun/p3.json -check-embedded
./xtund-t1 -identity /etc/xtun/identity.pem -print-pin >/dev/null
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
install -m755 xtund-t1 "$bin.newt1"
mv -f "$bin.newt1" "$bin"
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
pid=$(systemctl show -p MainPID --value xtund)
cmp "/proc/$pid/exe" ./xtund-t1
trap - EXIT HUP INT TERM
echo "xtund xhttp6-t1 升级完成，保留原有 BBR 和网卡队列配置。"
