#!/bin/sh
set -eu
cd "$(dirname "$0")"
fail() { echo "$*" >&2; exit 1; }
[ "$(id -u)" = 0 ] && [ -d /run/systemd/system ] || fail "请在 C 上以 root 执行。"
case "$(dpkg --print-architecture)" in
  amd64|arm64) bin="xtund-$(dpkg --print-architecture)" ;;
  *) fail "不支持的 CPU 架构" ;;
esac
sha256sum -c --quiet SHA256SUMS
unit=/etc/systemd/system/xtund.service
exe=/usr/local/bin/xtund
dir=/etc/xtun
key=$dir/identity.pem
marker=$dir/.xtund-retained
for f in "$unit" "$exe" "$dir" "$key" "$marker"; do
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
if [ -e "$unit" ]; then
  cmp -s xtund.service "$unit" || fail "服务文件已修改，停止卸载。"
  [ "$(systemctl show -p FragmentPath --value xtund.service)" = "$unit" ] || fail "服务来源不符。"
elif [ ! -e "$exe" ] && [ ! -e "$marker" ]; then
  echo "没有找到本包安装的 xtund 或保留的身份文件。"
  exit 0
fi
if [ -e "$exe" ]; then
  cmp -s "$bin" "$exe" || fail "程序版本不同，请使用对应版本的安装包。"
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
if [ -f "$unit" ]; then
  systemctl disable --now xtund.service
  rm -f -- "$unit"
  systemctl daemon-reload
fi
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
