#!/bin/sh
set -eu
cd "$(dirname "$0")"
. /etc/os-release
[ "$(id -u)" = 0 ] || { echo "Run as root" >&2; exit 1; }
case "$ID:$VERSION_ID" in
  debian:11|debian:12) ;;
  *) echo "Requires Debian 11 or 12" >&2; exit 1 ;;
esac
[ -d /run/systemd/system ] || { echo "systemd is not running" >&2; exit 1; }
version=$(systemctl --version | awk 'NR==1 {print $2}')
[ "$version" -ge 247 ] || { echo "Requires systemd 247+ for LoadCredential" >&2; exit 1; }
case "$(dpkg --print-architecture)" in
  amd64) bin=xtund-amd64 ;;
  arm64) bin=xtund-arm64 ;;
  *) echo "Requires amd64 or arm64" >&2; exit 1 ;;
esac
sha256sum -c SHA256SUMS
for item in /usr/local/bin/xtund /etc/systemd/system/xtund.service /lib/systemd/system/xtund.service; do
  if [ -e "$item" ] || [ -L "$item" ]; then
    echo "Fresh install only. Already exists: $item" >&2
    exit 1
  fi
done
dir=/etc/xtun
key=$dir/identity.pem
marker=$dir/.xtund-retained
if [ -e "$dir" ] || [ -L "$dir" ]; then
  if ! ( [ -d "$dir" ] && [ ! -L "$dir" ] && [ "$(stat -c %u:%a "$dir")" = 0:700 ] &&
         [ -f "$marker" ] && [ ! -L "$marker" ] && [ -f "$key" ] && [ ! -L "$key" ] &&
         [ "$(stat -c %u:%a "$key")" = 0:600 ] && [ "$(cat "$marker")" = "$(sha256sum "$key")" ] ); then
    echo "Existing /etc/xtun is not a verified retained identity. Stopping." >&2
    exit 1
  fi
  echo "沿用上次卸载保留的身份文件。"
else
  install -d -m 0700 "$dir"
fi
install -D -m 0755 "$bin" /usr/local/bin/xtund
pin=$(/usr/local/bin/xtund -print-pin)
if [ -f "$marker" ]; then rm -- "$marker"; fi
install -m 0644 xtund.service /etc/systemd/system/xtund.service
systemctl daemon-reload
systemctl enable --now xtund.service
systemctl is-active --quiet xtund.service
cat <<YAML

    xtun-opts:
      download-proxy: "netlab wg"
      upload-server: "127.0.0.1"
      relay-port: 58800
      cert-sha256: "$pin"
      fallback: false
      arq: true
      fec:
        enable: true
        mode: auto
        algorithm: reed-solomon
        data-shards: 8
        parity-shards: 2
        max-delay: 5
        max-overhead: 0.30
YAML
echo '以上是 UDP 示例。XHTTP 回程请移除 arq 和 fec 并设置 transport: xhttp。详见 v1.5-alpha2.md。'
