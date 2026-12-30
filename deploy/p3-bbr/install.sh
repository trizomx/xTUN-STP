#!/bin/sh
set -eu
cd "$(dirname "$0")"
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
state=/var/lib/xtun-p3-bbr
bin=/usr/local/bin/xtund-p3
unit=/etc/systemd/system/xtun-p3-bbr.service
fail(){ echo "$*" >&2; exit 1; }
[ "$(id -u)" = 0 ] && [ "$(uname -m)" = x86_64 ] || fail "需要 Debian amd64 root"
sha256sum -c SHA256SUMS >/dev/null
case "${1:-}" in
 --status)
  systemctl is-active xtund
  [ ! -f "$state/host" ] || sh "$state/host.sh" verify
  journalctl -b -u xtund -n 40 --no-pager | grep -E 'inner TCP|UDP backend' | tail -5
  exit 0;;
 --check|--inner-only|"") ;;
 *) fail "参数无效";;
esac
[ ! -e "$state" ] && [ ! -e "$unit" ] || fail "检测到已有升级记录，请先检查状态。"
systemctl is-active --quiet xtund || fail "xtund 未启动"
pid=$(systemctl show -p MainPID --value xtund)
[ "$(readlink "/proc/$pid/exe")" = "$bin" ] && [ -s /etc/xtun/p3.json ] || fail "需要已运行的 P3。请勿卸载。"
./xtund-p3 -embedded-config /etc/xtun/p3.json -check-embedded
./xtund-p3 -identity /etc/xtun/identity.pem -print-pin >/dev/null
mkdir -m700 "$state"
trap 'rm -f "$state/dev" "$state/cc" "$state/dq" "$state/rootq" "$state/qdisc-before.txt" "$state/host.sh" "$state/previous"; rmdir "$state"' EXIT
if [ "${1:-}" != --inner-only ];then
 for cmd in ip tc sysctl;do command -v "$cmd" >/dev/null || fail "缺少 $cmd，请安装 iproute2 和 procps";done
 dev=${IFACE:-$(ip -4 route get 1.1.1.1 | awk 'NR==1{for(i=1;i<NF;i++)if($i=="dev"){print $(i+1);exit}}')}
 [ -n "$dev" ] || fail "无法识别出口网卡"
 echo "$dev" >"$state/dev"
 install -m600 host.sh "$state/host.sh"
 sh "$state/host.sh" check
fi
echo "P3 预检通过"
[ "${1:-}" != --check ] || exit 0
install -m755 "$bin" "$state/previous"
recover(){
 trap - EXIT HUP INT TERM
 echo "升级失败，正在回滚"
 sh ./rollback.sh
 exit 1
}
trap recover EXIT
trap 'exit 1' HUP INT TERM
if [ "${1:-}" != --inner-only ];then
 touch "$state/host"
 install -m644 xtun-p3-bbr.service "$unit"
 systemctl daemon-reload
 systemctl enable --now xtun-p3-bbr.service
 sh "$state/host.sh" verify
fi
install -m755 xtund-p3 "$bin.bbr-new"
mv -f "$bin.bbr-new" "$bin"
systemctl restart xtund
sleep 2
systemctl is-active --quiet xtund
pid=$(systemctl show -p MainPID --value xtund)
cmp "/proc/$pid/exe" ./xtund-p3
trap - EXIT HUP INT TERM
echo "已更新 P3 内层 TCP 为 BBR。手机重连 UDP 节点。"
