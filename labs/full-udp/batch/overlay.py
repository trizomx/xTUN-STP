"""Build an experimental adapter overlay. Do not modify the production bind."""
import json
from pathlib import Path
import sys

core,lab = (Path(x).resolve() for x in sys.argv[1:])
root=Path(__file__).resolve().parents[3]
original=(root/'core/adapter/bind.go').read_text()
assert original==(core/'adapter/bind.go').read_text()
def replace(s,old,new):
    assert s.count(old)==1,old
    return s.replace(old,new)
s=replace(original,'"net"','"net"\n "os"')
s=replace(s,'type returnBind struct {','''type returnBind struct {
    frames, calls, largest, peak atomic.Int64''')
a=s.index('BatchSize() int {')
z=s.index('func (b *returnBind) Open',a)
s=replace(s,s[a:z],'''BatchSize() int {
    if os.Getenv("WG_BATCH")=="32" {return 32}
    return 1
}
''')
a=s.index('for i := 0; ; i++ {')
z=s.index('\n\t\t}',a)
s=s[:a]+'''n:=0
            if depth:=int64(len(b.queue)+1); depth>b.peak.Load(){ b.peak.Store(depth) }
        drain:
            for {
                ep,e:=b.ParseEndpoint(remote)
                if e!=nil {return 0,e}
                eps[n]=ep
                sizes[n]=copy(pkts[n],data.Data)
                n++
                if n>=len(pkts){break}
                select {case data= <-b.queue: default:break drain}
            }
            b.calls.Add(1)
            b.frames.Add(int64(n))
            if int64(n)>b.largest.Load(){b.largest.Store(int64(n))}
            return n,nil'''+s[z:]
test=(root/'labs/full-udp/client.go.txt').read_text()
test=replace(test,'before := sockets()', '''before := sockets()
            b.frames.Store(0);b.calls.Store(0);b.largest.Store(0);b.peak.Store(0)''')
test=replace(test,'fmt.Printf("ROW,','''if b.calls.Load()==0||b.largest.Load()>int64(b.BatchSize()){t.Fatal("batch accounting")}
            fmt.Printf("ROW,%d,%d,%d,%d,%d,",b.BatchSize(),b.frames.Load(),b.calls.Load(),b.largest.Load(),b.peak.Load())
            fmt.Printf("''')
files={'bind.go':s,'xtun_loop_test.go':test}
for name,src in files.items():
    (lab/name).write_text(src)
(lab/'batch.json').write_text(json.dumps({'Replace':{str(core/'adapter'/n):str(lab/n) for n in files}}))
