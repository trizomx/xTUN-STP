#!/bin/sh
set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
cd /var/lib/xtun-p3-bbr
dev=$(cat dev)
cc=net.ipv4.tcp_congestion_control
dq=net.core.default_qdisc
rootq() { tc qdisc show dev "$dev" | awk '$4=="root"{print $2,$3}'; }
safe() {
 case "$(rootq)" in
  "fq "*|"fq_codel 0:"|"pfifo_fast 0:"|"cake 0:") ;;
  *) echo "$dev 当前队列无法安全自动替换，保留原配置。" >&2; exit 1;;
 esac
}
verify() {
 echo "Linux TCP=$(sysctl -n "$cc") default_qdisc=$(sysctl -n "$dq") $dev=$(rootq)"
 [ "$(sysctl -n "$cc")" = bbr ] && [ "$(sysctl -n "$dq")" = fq ] && [ "$(rootq | cut -d' ' -f1)" = fq ]
}
case "$1" in
 check)
  safe
  sysctl -n "$cc" >cc
  sysctl -n "$dq" >dq
  rootq >rootq
  tc -s qdisc show dev "$dev" >qdisc-before.txt
  cat cc dq rootq
  ;;
 apply)
  safe
  modprobe tcp_bbr 2>/dev/null || :
  modprobe sch_fq 2>/dev/null || :
  sysctl -qw "$cc=bbr"
  sysctl -qw "$dq=fq"
  case "$(rootq)" in
   "fq "*) ;;
   *) tc qdisc replace dev "$dev" root handle 7b30: fq;;
  esac
  verify
  ;;
 verify) verify;;
 restore)
  if [ "$(sysctl -n "$cc")" = bbr ]; then sysctl -qw "$cc=$(cat cc)"; fi
  if [ "$(sysctl -n "$dq")" = fq ]; then sysctl -qw "$dq=$(cat dq)"; fi
  if [ "$(rootq)" = "fq 7b30:" ] && [ "$(cat rootq)" != "fq 7b30:" ];then
   tc qdisc del dev "$dev" root
  fi
  old=$(cut -d' ' -f1 rootq)
  if [ "$(rootq | cut -d' ' -f1)" != "$old" ]; then
   case "$(rootq)" in
    *" 0:") tc qdisc replace dev "$dev" root "$old";;
    *) echo "网卡队列已被其他配置修改，请查看 qdisc-before.txt"; exit 1;;
   esac
  fi
  echo "恢复后 $dev=$(rootq)"
  ;;
 *) exit 2;;
esac
