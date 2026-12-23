#!/bin/sh
set -eu
cd "$(dirname "$0")"
fail() { echo "$*" >&2; exit 1; }
[ "$(id -u)" = 0 ] && [ -d /run/systemd/system ] || fail "请在目标服务器以 root 执行。"
force=0
case "$#:${1:-}" in
  0:) ;;
  1:--force) force=1 ;;
  *) fail "用法 sh uninstall-debian12.sh [--force]" ;;
esac
if [ "$force" = 0 ]; then
case "$(dpkg --print-architecture)" in
  amd64|arm64) bin="xtund-$(dpkg --print-architecture)" ;;
  *) fail "不支持的 CPU 架构" ;;
esac
sha256sum -c --quiet SHA256SUMS
else
  echo "强制卸载 $(hostname) 上的 xtund，跳过安装包及版本比对。"
fi
unit=/etc/systemd/system/xtund.service
exe=/usr/local/bin/xtund
dir=/etc/xtun
key=$dir/identity.pem
marker=$dir/.xtund-retained
dropdir=$unit.d
drop=$dropdir/50-tcp-return.conf
for f in "$dropdir" "$drop" "$unit" "$exe" "$dir" "$key" "$marker"; do
  [ ! -L "$f" ] || fail "检测到符号链接，停止卸载 $f"
done
if [ -e "$dir" ]; then
  [ -d "$dir" ] && [ "$(stat -c %u:%a "$dir")" = 0:700 ] || fail "身份目录权限异常"
fi
if [ -e "$key" ]; then
  [ -f "$key" ] && [ "$(stat -c %u:%a "$key")" = 0:600 ] || fail "身份文件权限异常"
fi
if [ -e "$marker" ]; then
  [ -f "$marker" ] && [ -f "$key" ] && [ "$(cat "$marker")" = "$(sha256sum "$key")" ] || fail "保留的身份文件已变化，请手动核对。"
fi
for f in "$exe" "$unit" "$drop"; do
  [ ! -e "$f" ] || [ -f "$f" ] || fail "路径异常 $f"
done
if [ "$force" = 0 ]; then
  if [ -e "$unit" ]; then
    cmp -s xtund.service "$unit" || fail "服务文件已修改。核对后可使用 --force。"
  elif [ ! -e "$exe" ] && [ ! -e "$marker" ]; then
    echo "没有找到本包安装的 xtund 或保留的身份文件。"
    exit 0
  fi
  if [ -e "$exe" ]; then
    cmp -s "$bin" "$exe" || fail "程序版本不同。核对后可使用 --force。"
  fi
fi
fragment=$(systemctl show -p FragmentPath --value xtund.service) || fail "无法检查服务来源"
if [ -n "$fragment" ] || [ -f "$unit" ]; then
  [ "$fragment" = "$unit" ] || fail "服务来源不符。"
fi
if [ -f "$drop" ]; then
  echo "选 1 保留 $drop，选 2 同时删除该文件。"
fi
printf '%s\n' '1) 卸载 xtund，保留证书和私钥，重装沿用原指纹' '2) 彻底卸载 xtund，删除证书和私钥，重装需要更新指纹' '0) 取消'
printf '请选择 [0/1/2]：'
read -r choice || exit 1
case "$choice" in
  1) ;;
  2) printf '此操作不可撤销。输入 DELETE 确认：'
     read -r answer || exit 1
     [ "$answer" = DELETE ] || { echo 已取消; exit 0; } ;;
  *) echo 已取消; exit 0 ;;
esac
if [ -n "$fragment" ] || [ "$(systemctl show -p LoadState --value xtund.service)" != not-found ]; then
  systemctl stop xtund.service
  if [ -f "$unit" ]; then
    systemctl disable xtund.service
  fi
fi
rm -f -- "$unit"
if [ "$choice" = 2 ]; then
  rm -f -- "$drop"
  if [ -d "$dropdir" ]; then
    rmdir "$dropdir" || echo "已保留其他服务覆盖文件。"
  fi
fi
systemctl daemon-reload
if [ "$choice" = 1 ] && [ -f "$key" ]; then
  umask 077
  sha256sum "$key" > "$marker"
  echo "已保留 $key"
else
  rm -f -- "$key" "$marker"
  if [ -d "$dir" ]; then
    rmdir "$dir" || echo "目录中有其他内容，已保留。"
  fi
fi
rm -f -- "$exe"
echo "xtund 卸载完成。"
