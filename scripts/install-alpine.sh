#!/bin/sh
# Fresh Alpine/OpenRC installation for the C relay. No firewall or Xray edits.
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] && [ -f /etc/alpine-release ] && command -v rc-service >/dev/null || {
  echo "Requires Alpine Linux, OpenRC and root" >&2; exit 1; }
case "$(uname -m)" in
  x86_64) bin=xtund-amd64 ;;
  aarch64) bin=xtund-arm64 ;;
  *) echo "Unsupported CPU" >&2; exit 1 ;;
esac
[ -f "$bin" ] || exit 1
for item in /etc/init.d/xtund /usr/local/bin/xtund /etc/xtun; do
  if [ -e "$item" ] || [ -L "$item" ]; then
    echo "Already exists: $item. Fresh install only." >&2
    exit 1
  fi
done
if id xtund >/dev/null 2>&1; then
  echo "Account xtund already exists. Check manually." >&2
  exit 1
fi
addgroup -S xtund
adduser -S -D -H -s /sbin/nologin -G xtund xtund
mkdir -p /usr/local/bin
cp "$bin" /usr/local/bin/xtund
chmod 755 /usr/local/bin/xtund
mkdir -m 750 /etc/xtun
chgrp xtund /etc/xtun
pin=$(/usr/local/bin/xtund -print-pin)
chown xtund:xtund /etc/xtun/identity.pem
cat > /etc/init.d/xtund <<'RC'
#!/sbin/openrc-run
command="/usr/local/bin/xtund"
command_user="xtund:xtund"
command_args="-listen 127.0.0.1:58800 -udp :58800 -wg 127.0.0.1:45399"
command_background=yes
pidfile="/run/xtund.pid"
depend() {
    need net
}
RC
chmod 755 /etc/init.d/xtund
rc-update add xtund default
rc-service xtund start
cat <<YAML

    xtun-opts:
      download-proxy: "netlab wg"
      upload-server: "127.0.0.1"
      relay-port: 58800
      cert-sha256: "$pin"
      fallback: false
      arq: true
YAML
