#!/bin/sh
set -eu
[ "$(id -u)" = 0 ]
dir=${1:-}
printf '%s\n' "$dir" | grep -Eq '^/var/backups/xtund\.[a-zA-Z0-9]{8}$'
[ -d "$dir" ] && [ ! -L "$dir" ] && [ "$(stat -c %u:%a "$dir")" = 0:700 ]
[ -f "$dir/xtund" ] && [ ! -L "$dir/xtund" ] && [ "$(stat -c %u:%a "$dir/xtund")" = 0:700 ]
tmp=$(mktemp /usr/local/bin/.xtund.XXXXXXXX)
trap 'rm -f -- "$tmp"' EXIT
install -m 0755 "$dir/xtund" "$tmp"
mv -fT "$tmp" /usr/local/bin/xtund
systemctl restart xtund.service
sleep 2
systemctl is-active xtund.service
