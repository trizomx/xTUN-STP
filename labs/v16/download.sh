#!/bin/bash
# IPv6 loopback, shared uplink and return. Only the test binary drops packets.
set -euo pipefail
cd "$(dirname "$0")/../.."
: "${REAL_XRAY:?}" "${CORE:?}"
lab=$(mktemp -d)
trap 'rm -rf "$lab"' EXIT
export XTUN_TEST_RELAY="$lab/testrelay" XTUN_TEST_XRAY="$PWD/labs/embedded-wg/xhttp-only.py"
sed -n '/^sed -e .*publicTarget/p; /^cat > "\$XTUN_TEST_RELAY"/,/^chmod 700/p' labs/embedded-wg/phone-smoke.sh > "$lab/setup"
source "$lab/setup"
python3 - "$lab" <<'PY'
import sys,json,os
from pathlib import Path
p=Path(sys.argv[1])
server=Path('cmd/xtund/main.go').resolve()
s=server.read_text().replace('import (','import (\n rnd "math/rand";"strconv"').replace('send := func(data []byte) error {', '''loss,_:=strconv.Atoi(os.Getenv("LOSS"))
 random:=rnd.New(rnd.NewSource(16))
 var lock sync.Mutex
 send:=func(data []byte)error{
 lock.Lock()
 defer lock.Unlock()
 if len(data)>32 && random.Intn(100)<loss{return nil}
 ''')
(p/'server.go').write_text(s)
(p/'local.json').write_text(json.dumps({"Replace":{str(server):str(p/'server.go'),str(server.with_name('flows.go')):str(p/'local.go')}}))
s=Path('core/adapter/xtun_loop_test.go').read_text()
s=s.replace('io.Copy(c, c)','c.Write(bytes.Repeat([]byte{42},2<<20))')
s=s[:s.index('c, e := proxy.DialContext')]+'''
 count:=1
 if os.Getenv("FLOWS")=="5"{count=5}
 done:=make(chan error,count)
 begin:=time.Now()
 for i:=0;i<count;i++{
 go func(){
 c,e:=proxy.DialContext(ctx,&C.Metadata{NetWork:C.TCP,DstIP:netip.MustParseAddr("192.0.2.1"),DstPort:uint16(l.Addr().(*net.TCPAddr).Port)})
 if e!=nil{done<-e;return}
 defer c.Close()
 c.SetDeadline(time.Now().Add(18*time.Second))
 b:=make([]byte,2<<20)
 if _,e=io.ReadFull(c,b);e==nil&&!bytes.Equal(b,bytes.Repeat([]byte{42},len(b))){e=fmt.Errorf("wrong bytes")}
 done<-e
 }()
 }
 for i:=0;i<count;i++{if e:=<-done;e!=nil{t.Fatal(e)}}
 fmt.Printf("DOWNLOAD,%s,%d,%.3f\\n",os.Getenv("LOSS"),count,float64(count*(2<<20)*8)/time.Since(begin).Seconds()/1e6)
 })
 }
}
 '''
(p/'test.go').write_text(s)
(p/'client.json').write_text(json.dumps({"Replace":{os.environ['CORE']+'/adapter/xtun_loop_test.go':str(p/'test.go')}}))
PY
CGO_ENABLED=0 go build -overlay="$lab/local.json" -o "$lab/p3test" ./cmd/xtund
(cd "$CORE"; go test -overlay="$lab/client.json" -tags with_gvisor -mod=readonly -vet=off -c -o "$lab/test" ./adapter)
for LOSS in 0 10;do
 for FLOWS in 1 5;do
  LOSS=$LOSS FLOWS=$FLOWS "$lab/test" -test.timeout=30s -test.v -test.run='^TestXTunLoop$/IPv6/udp$'
 done
done
