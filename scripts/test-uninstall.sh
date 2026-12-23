#!/bin/sh
set -eu
cd "$(dirname "$0")"
t=$(mktemp -d)
trap 'rm -rf -- "$t"' EXIT
mkdir -p "$t/etc/systemd/system/xtund.service.d" "$t/etc/xtun" "$t/usr/local/bin" "$t/run/systemd/system"
sed -e "s@/etc/@$t/etc/@g;s@/usr/local/bin/@$t/usr/local/bin/@g;s@/run/systemd/system@$t/run/systemd/system@g" uninstall-debian12.sh > "$t/test.sh"
cd "$t"
cat >systemctl <<'MOCK'
#!/bin/sh
u=$PWD/etc/systemd/system/xtund.service
case "$3" in
FragmentPath) if [ -e "$u" ]; then echo "$u"; fi ;;
LoadState) echo not-found ;;
*) echo "$1" >> actions ;;
esac
MOCK
printf '#!/bin/sh\necho 0\n' >id
printf '#!/bin/sh\necho "0:$(/usr/bin/stat -c %%a "$3")"\n' >stat
chmod +x id stat systemctl
export PATH="$t:$PATH"
unit=etc/systemd/system/xtund.service
echo modified >"$unit"
touch "$unit.d/50-tcp-return.conf" "$unit.d/custom.conf" usr/local/bin/xtund
chmod 700 etc/xtun
echo key >etc/xtun/identity.pem
chmod 600 etc/xtun/identity.pem
echo original >xtund.service
sha256sum xtund.service >SHA256SUMS
if sh test.sh </dev/null 2>err; then exit 1; fi
grep -q '服务文件已修改' err
rm SHA256SUMS
printf '2\nNO\n' | sh test.sh --force
test ! -e actions
printf '1\n' | sh test.sh --force
test ! -e "$unit"
test ! -e usr/local/bin/xtund
test -f "$unit.d/50-tcp-return.conf"
sha256sum -c etc/xtun/.xtund-retained
printf '2\nDELETE\n' | sh test.sh --force
test ! -e etc/xtun
test ! -e "$unit.d/50-tcp-return.conf"
test -f "$unit.d/custom.conf"
ln -s "$unit.d/custom.conf" usr/local/bin/xtund
if sh test.sh --force </dev/null 2>err; then exit 1; fi
grep -q '符号链接' err
echo PASS
