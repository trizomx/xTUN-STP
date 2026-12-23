#!/bin/sh
# Upgrade only the executable. Never rewrite the unit, port mapping or identity.
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "请以 root 执行"; exit 1; }
. /etc/os-release
case "$ID:$VERSION_ID" in debian:11|debian:12) ;; *) echo "需要 Debian 11 或 12"; exit 1;; esac
case "$(dpkg --print-architecture)" in
  amd64|arm64) bin="xtund-$(dpkg --print-architecture)" ;;
  *) echo "不支持的 CPU 架构"; exit 1 ;;
esac
sha256sum -c --quiet SHA256SUMS
exe=/usr/local/bin/xtund
unit=/etc/systemd/system/xtund.service
key=/etc/xtun/identity.pem
for item in "$exe" "$unit" "$key"; do
  [ -f "$item" ] && [ ! -L "$item" ] && [ "$(stat -c %u "$item")" = 0 ] || {
    echo "无法确认现有安装，停止升级 $item"; exit 1; }
done
[ "$(systemctl show -p FragmentPath --value xtund.service)" = "$unit" ]
systemctl show -p ExecStart --value xtund.service | grep -Fq 'path=/usr/local/bin/xtund '
systemctl is-active --quiet xtund.service || { echo '请先确认现有服务正常运行'; exit 1; }
if cmp -s "$bin" "$exe"; then echo '当前已是此版本'; exit 0; fi
umask 077
mkdir -p /var/backups
backup=$(mktemp -d /var/backups/xtund.XXXXXXXX)
install -m 0700 "$exe" "$backup/xtund"
echo "原版程序已备份到 $backup/xtund"
tmp=$(mktemp /usr/local/bin/.xtund.XXXXXXXX)
trap 'rm -f -- "$tmp"' EXIT
install -m 0755 "$bin" "$tmp"
mv -fT "$tmp" "$exe"
if systemctl restart xtund.service && sleep 2 && systemctl is-active --quiet xtund.service; then
  echo 'xtund 已启动。身份文件与服务配置未改动。XHTTP 回程使用 127.0.0.2 与上行同端口，忽略旧 XTUN_TCP_RETURN。'
  echo "如需回退，执行 sh rollback-debian.sh $backup"
else
  echo '服务启动失败，正在恢复原程序。' >&2
  sh rollback-debian.sh "$backup"
  exit 1
fi
