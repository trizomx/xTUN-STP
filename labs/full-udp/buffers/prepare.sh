#!/bin/bash
# Run from a checkout that already has the verified Mihomo source archive.
set -euo pipefail
cd "$(dirname "$0")/../../.."
: "${LAB:?Set LAB to an empty absolute temporary directory}"
[[ $LAB == /* && -d $LAB && -z $(ls -A "$LAB") ]]
root=$PWD
archive=$root/dist/mihomo.tgz
echo "d30a404516000f336457e2e06af3b810b9296795e8ec5ff108da38fbb18b5715  $archive" | sha256sum -c -
python3 - "$LAB" <<'PY'
from pathlib import Path
import json,sys
lab=Path(sys.argv[1])
file=Path('cmd/xtund/main.go').resolve()
s=file.read_text()
assert s.count('defer wg.Close()')==1
(lab/'server.go').write_text(s.replace('defer wg.Close()', '''defer wg.Close()
 if os.Getenv("WGBUF")=="1"{if e:=wg.(*net.UDPConn).SetReadBuffer(512<<10);e!=nil{panic(e)}}'''))
(lab/'server.json').write_text(json.dumps({"Replace":{str(file):str(lab/'server.go')}}))
PY
go build -overlay="$LAB/server.json" -o "$LAB/relay" ./cmd/xtund
mkdir "$LAB/core"
tar -xzf "$archive" -C "$LAB/core" --strip-components=1
cp core/adapter/*.go "$LAB/core/adapter/"
cp core/outbound/*.go "$LAB/core/adapter/outbound/"
cp -r internal/link "$LAB/core/internal/"
cp labs/full-udp/client.go.txt "$LAB/core/adapter/xtun_loop_test.go"
cd "$LAB/core"
python3 "$root/scripts/overlay.py"
go test -vet=off -tags with_gvisor -mod=readonly -c -o "$LAB/client" ./adapter
