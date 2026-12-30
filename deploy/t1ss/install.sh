#!/bin/sh
set -eu
cd "$(dirname "$0")"
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
fail(){ echo "$*" >&2; exit 1; }
bin=/usr/local/bin/xtund-p3
drop=/etc/systemd/system/xtund.service.d/95-xtun-ss.conf
state=/var/lib/xtun-t1ss
[ "$(id -u)" = 0 ] && [ "$(uname -m)" = x86_64 ] || fail "需要 Debian amd64 root"
sha256sum -c SHA256SUMS >/dev/null
systemctl is-active --quiet xtund || fail "xtund 未运行"
pid=$(systemctl show -p MainPID --value xtund)
[ "$(readlink "/proc/$pid/exe")" = "$bin" ] && [ -s /etc/xtun/p3.json ] && [ -s /etc/xtun/identity.pem ] || fail "需要已运行的 P3 或 P3 BBR，保留旧服务与原证书"
cmp "$bin" "/proc/$pid/exe" || fail "磁盘与运行版本不同，停止升级"
tr "\000" "\n" < "/proc/$pid/cmdline" | grep -Fxq -- "-embedded-config" || fail "运行中的 xtund 未启用内置 WG"
if tr "\000" "\n" < "/proc/$pid/cmdline" | grep -Eq "^--?tcp-(age|pending)(=|$)"; then fail "已有自定义窗口参数，请检查启动配置"; fi
if [ "${1:-}" = --show ];then
 read -r port password < "$state/ss.conf"
 printf 'port: %s\ncipher: chacha20-ietf-poly1305\npassword: "%s"\n' "$port" "$password"
 exit 0
fi
if [ "${1:-}" = --status ];then
 cmp ./xtund-t1ss "/proc/$pid/exe" || fail "运行中的程序不是本包版本"
 cmp "$drop" "$state/drop"
 echo "xtund xhttp6-t1-ss 已运行，SS TCP 端口 $(cut -d' ' -f1 "$state/ss.conf")"
 if [ -f /var/lib/xtun-p3-bbr/host.sh ];then sh /var/lib/xtun-p3-bbr/host.sh verify;fi
 exit 0
fi
[ ! -e "$state" ] || fail "已有 xhttp6-t1-ss 备份，请检查 --status 或先回滚"
./xtund-t1ss -embedded-config /etc/xtun/p3.json -check-embedded
./xtund-t1ss -identity /etc/xtun/identity.pem -print-pin >/dev/null
echo "预检通过"
[ "${1:-}" != --check ] || exit 0
[ "$#" = 0 ] || fail "仅支持 --check、--status 或无参数"
[ ! -e "$drop" ] && [ ! -L "$drop" ] || fail "SS 配置已存在"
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
./xtund-t1ss -ss-init > "$state/ss.conf"
mkdir -p "$(dirname "$drop")"
cat > "$state/drop" <<EOF
[Service]
LoadCredential=xtun-ss:$state/ss.conf
Environment="XTUN_SS_CONFIG=%d/xtun-ss"
EOF
install -m644 "$state/drop" "$drop"
systemctl daemon-reload
install -m755 xtund-t1ss "$bin.newt1ss"
mv -f "$bin.newt1ss" "$bin"
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
pid=$(systemctl show -p MainPID --value xtund)
cmp "/proc/$pid/exe" ./xtund-t1ss
tr "\000" "\n" < "/proc/$pid/environ" | grep -Fxq 'XTUN_SS_CONFIG=/run/credentials/xtund.service/xtun-ss'
trap - EXIT HUP INT TERM
echo "SS TCP 端口 $(cut -d' ' -f1 "$state/ss.conf")，执行 sh install.sh --show 查看密码。"
echo "xtund xhttp6-t1-ss 升级完成，保留原有 BBR 和网卡队列配置。"
