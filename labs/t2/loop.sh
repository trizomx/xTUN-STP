#!/bin/bash
# Test-only overlays. No destination remapping in the deployment binary.
set -euo pipefail
cd "${T1_SS_ROOT:?set T1_SS_ROOT to the T1-SS source directory}"
: "${REAL_XRAY:?absolute Xray path}" "${CORE:?absolute path to prepared Mihomo}"
lab=$(mktemp -d)
trap 'rm -rf "$lab"' EXIT
export SSH_LAB="$lab"
python3 labs/embedded-wg/ssh-lab.py "$lab" &
sshpid=$!
trap 'kill "$sshpid" 2>/dev/null || true; wait "$sshpid" || true; rm -rf "$lab"' EXIT
for i in {1..60};do [[ -s "$lab/hostkey" ]] && break; sleep .1;done
test -s "$lab/hostkey"
export XTUN_TEST_RELAY="$lab/testrelay" XTUN_TEST_XRAY="$PWD/labs/embedded-wg/xhttp-only.py"
sed -e '/func publicTarget.*{/a return dst.Addr().String()=="192.0.2.1"' -e '/out, err := d.DialContext/i dst=netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"),dst.Port())' cmd/xtund/flows.go > "$lab/local.go"
echo '{"Replace":{"'$(pwd)'/cmd/xtund/flows.go":"'$lab'/local.go"}}' > "$lab/local.json"
CGO_ENABLED=0 go build -overlay="$lab/local.json" -o "$lab/p3test" ./cmd/xtund
cat > "$XTUN_TEST_RELAY" <<'PY'
#!/usr/bin/python3
import os,sys,json,subprocess
a=sys.argv[1:]
if '-print-pin' not in a:
 with open("relay.log","w") as stream: os.dup2(stream.fileno(),2)
 s=json.load(open("config.json"))["inbounds"][0]["settings"]
 json.dump(dict(secretKey=s["secretKey"],publicKey=s["peers"][0]["publicKey"]),open("wg.json","w"))
 cfg=subprocess.check_output([os.path.join(os.path.dirname(__file__),'p3test'),'-ss-init'])
 open('ss.txt','wb').write(cfg)
 a+=['-embedded-config','wg.json','-ss-config','ss.txt']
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
cat > "$lab/ss" <<'GO'
            var options []ProxyOption
            var route map[string]any
            if mode=="udp" || os.Getenv("CASE")!="old" {
                if mode=="xhttp"{
                    route=map[string]any{}
                    for k,v:=range node{route[k]=v}
                    delete(route,"xtun-opts")
                    route["server"]=host
                    route["port"]=port
                    route["name"]="back"
                    node["xtun-opts"].(map[string]any)["return-proxy"]="back"
                }
                data,err:=os.ReadFile(dir+"/ss.txt")
                if err!=nil {t.Fatal(err)}
                var ssport int
                var password string
                if _,err:=fmt.Sscan(string(data),&ssport,&password);err!=nil{t.Fatal(err)}
                root:=os.Getenv("SSH_LAB")
                login,_:=os.ReadFile(root+"/login")
                hostkey,_:=os.ReadFile(root+"/hostkey")
                var sshPort int
                var secret string
                if _,err=fmt.Sscan(string(login),&sshPort,&secret);err!=nil{t.Fatal(err)}
                if err=os.WriteFile(fmt.Sprintf("%s/port-%d",root,ssport),nil,0600);err!=nil{t.Fatal(err)}
                jump,err:=ParseProxy(map[string]any{"type":"ssh","name":"jump","server":"127.0.0.1","port":sshPort,"username":"lab","password":secret,"host-key":[]string{strings.TrimSpace(string(hostkey))}})
                if err!=nil{t.Fatal(err)}
                defer jump.Close()
                options=append(options,WithTunnelForAPI(ssLabTunnel{jump:jump}))
                node=map[string]any{"type":"ss","dialer-proxy":"jump","name":"test","server":"127.0.0.1","port":ssport,"cipher":"chacha20-ietf-poly1305","password":password,"xtun-opts":node["xtun-opts"]}
                if os.Getenv("CASE")=="direct"{delete(node,"dialer-proxy")}
            }
GO
sed -i "/node\[.reality-opts.\] =/r $lab/ss" "$lab/test.go"
sed -i 's/base, e := ParseProxy(node)/base, e := ParseProxy(node,options...)/' "$lab/test.go"
cat >"$lab/links" <<'GO'
            nodes:=[]map[string]any{node,peer,{"name":"jump","type":"ssh"}}
            node["xtun-opts"].(map[string]any)["download-proxy"]="wg"
            if route!=nil{nodes=append(nodes,route);peer["server"]="192.0.2.123"}
            links,err:=XTunLinks(nodes)
            if err!=nil||len(links)!=1{t.Fatal(err)}
            proxy, e := links[0].Build(base,nodes)
GO
sed -i "/proxy, e := NewXTunProxy(base, node, peer)/ {
r $lab/links
d
}" "$lab/test.go"
cat >>"$lab/test.go" <<'GO'
type ssLabTunnel struct{C.Tunnel; jump C.Proxy}
func(t ssLabTunnel)Proxies()map[string]C.Proxy{return map[string]C.Proxy{"jump":t.jump}}
GO
echo '{"Replace":{"'$CORE'/adapter/xtun_loop_test.go":"'$lab'/test.go"}}' > "$lab/client.json"
cd "$CORE"
go test -overlay="$lab/client.json" -vet=off -tags with_gvisor -mod=readonly -count=1 -timeout=50s -run='^TestXTunLoop$/IPv./(xhttp|udp)$' -v ./adapter
