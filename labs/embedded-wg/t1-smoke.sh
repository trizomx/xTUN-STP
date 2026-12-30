#!/bin/bash
# Test-only overlays. No destination remapping in the deployment binary.
set -euo pipefail
cd "$(dirname "$0")/../.."
: "${REAL_XRAY:?absolute Xray path}" "${CORE:?absolute path to prepared Mihomo}"
lab=$(mktemp -d)
trap 'rm -rf "$lab"' EXIT
export XTUN_TEST_RELAY="$lab/testrelay" XTUN_TEST_XRAY="$PWD/labs/embedded-wg/xhttp-only.py"
sed -e '/func publicTarget.*{/a return dst.Addr().String()=="192.0.2.1"' -e '/out, err := d.DialContext/i dst=netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"),dst.Port())' cmd/xtund/flows.go > "$lab/local.go"
echo '{"Replace":{"'$(pwd)'/cmd/xtund/flows.go":"'$lab'/local.go"}}' > "$lab/local.json"
CGO_ENABLED=0 go build -overlay="$lab/local.json" -o "$lab/p3test" ./cmd/xtund
cat > "$XTUN_TEST_RELAY" <<'PY'
#!/usr/bin/python3
import os,sys,json
a=sys.argv[1:]
if '-print-pin' not in a:
 with open("relay.log","w") as stream: os.dup2(stream.fileno(),2)
 s=json.load(open("config.json"))["inbounds"][0]["settings"]
 json.dump(dict(secretKey=s["secretKey"],publicKey=s["peers"][0]["publicKey"]),open("wg.json","w"))
 a+=['-embedded-config','wg.json']
os.execv(os.path.join(os.path.dirname(__file__),'p3test'),['p3test']+a)
PY
chmod 700 "$XTUN_TEST_RELAY"
cat > "$lab/udp" <<'GO'
            if mode=="xhttp" {
                results:=make(chan error,5)
                for j:=0;j<5;j++{
                    go func(){
                        results<-func()error{
                            conn,err:=proxy.DialContext(ctx,&C.Metadata{NetWork:C.TCP,DstIP:netip.MustParseAddr("192.0.2.1"),DstPort:uint16(l.Addr().(*net.TCPAddr).Port)})
                            if err!=nil{return err}
                            defer conn.Close()
                            conn.SetDeadline(time.Now().Add(10*time.Second))
                            send,recv:=make([]byte,32768),make([]byte,32768)
                            for k:=0;k<64;k++{
                                rand.Read(send)
                                if _,err:=conn.Write(send);err!=nil{return err}
                                if _,err:=io.ReadFull(conn,recv);err!=nil{return err}
                                if !bytes.Equal(send,recv){return io.ErrUnexpectedEOF}
                            }
                            return nil
                        }()
                    }()
                }
                for j:=0;j<5;j++{if err:=<-results;err!=nil{t.Fatal(err)}}
                if s.bind.status()!="XHTTP"+family+"_6"{t.Fatal(s.bind.status())}
                t.Log("5 x 2 MiB verified",s.bind.status())
            }
            u,err:=net.ListenUDP("udp4",&net.UDPAddr{IP:net.IPv4(127,0,0,1)})
            if err!=nil{t.Fatal(err)}
            defer u.Close()
            dst:=&net.UDPAddr{IP:net.IPv4(192,0,2,1),Port:u.LocalAddr().(*net.UDPAddr).Port}
            pc,err:=s.ListenPacketContext(ctx,&C.Metadata{NetWork:C.UDP,DstIP:netip.MustParseAddr("192.0.2.1"),DstPort:uint16(dst.Port)})
            if err!=nil{t.Fatal(err)}
            defer pc.Close()
            u.SetDeadline(time.Now().Add(5*time.Second))
            pc.SetReadDeadline(time.Now().Add(5*time.Second))
            payload:=make([]byte,1250)
            buf:=make([]byte,1500)
            for i:=0;i<10;i++{
                rand.Read(payload)
                if _,err=pc.WriteTo(payload,dst);err!=nil{t.Fatal(err)}
                n,from,err:=u.ReadFromUDP(buf)
                if err!=nil||!bytes.Equal(buf[:n],payload){t.Fatal("UDP send",err)}
                if _,err=u.WriteToUDP(buf[:n],from);err!=nil{t.Fatal(err)}
                n,_,err=pc.ReadFrom(buf)
                if err!=nil||!bytes.Equal(buf[:n],payload){t.Fatal("UDP receive",err)}
            }
            report,err:=os.ReadFile(dir+"/relay.log")
            if err!=nil||!bytes.Contains(report,[]byte("inner TCP active: cc=bbr")){t.Fatal("BBR not confirmed",err)}
GO
sed "/defer c.Close()$/r $lab/udp" core/adapter/xtun_loop_test.go > "$lab/test.go"
echo '{"Replace":{"'$CORE'/adapter/xtun_loop_test.go":"'$lab'/test.go"}}' > "$lab/client.json"
cd "$CORE"
go test -overlay="$lab/client.json" -vet=off -tags with_gvisor -mod=readonly -count=1 -timeout=50s -run='^TestXTunLoop$/IPv./(xhttp|udp)$' -v ./adapter
