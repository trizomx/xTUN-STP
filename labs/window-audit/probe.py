"""Build an instrumented server via go -overlay, never edit production code."""

import json
import pathlib
import sys

P = pathlib.Path
out = P(sys.argv[1]).resolve()
src = P("cmd/xtund/tcp.go").resolve()
s = src.read_text()


def edit(a, b):
    global s
    assert s.count(a) == 1, a
    s = s.replace(a, b)


edit("import (", 'import (\n "os"; "fmt"; "strconv"')
edit(
    "defer wg.Close()",
    """defer wg.Close()
 if size,_:=strconv.Atoi(os.Getenv("AUDIT_BUF"));size>0{
 if err:=wg.SetReadBuffer(size);err!=nil{panic(err)}
 }""",
)
edit(
    "cursor := 0",
    """cursor := 0
 limit,_:=strconv.Atoi(os.Getenv("AUDIT_LIMIT"))
 age,_:=strconv.Atoi(os.Getenv("AUDIT_AGE"))
 if limit<1||age<1 {panic("missing test parameters")}
 file,err:=os.Create(os.Getenv("AUDIT_LOG"));if err!=nil{panic(err)};defer file.Close()
 if err:=os.WriteFile(os.Getenv("AUDIT_LOG")+".port",[]byte(fmt.Sprintf("0100007F:%04X",wg.LocalAddr().(*net.UDPAddr).Port)),0600);err!=nil{panic(err)}
 var total, blocked,full,aged,queued,repairs int
 var last=time.Now()
 """,
)
edit("len(x.pending) >= 128", "len(x.pending) >= limit")
edit("> 55*time.Millisecond", "> time.Duration(age)*time.Millisecond")
edit("budget -= 25", "repairs++;budget -= 25")
edit(
    "case now := <-tick.C:",
    """case now := <-tick.C:
 total++
 if len(backlog)>0 {blocked++}
 sum,peak,stale,largest:=0,0,0,0
 for _,z:=range lanes{
 if z==nil{continue}
 n:=len(z.pending);sum+=n;peak=max(peak,n);largest=max(largest,len(z.out))
 if n>=limit{full++}
 if n>0&&now.Sub(z.pending[0].sent)>time.Duration(age)*time.Millisecond{aged++;stale++}
 if len(z.out)>=cap(z.out)-2{queued++}
 }
 if now.Sub(last)>=50*time.Millisecond{
 fmt.Fprintln(file,now.UnixMilli(),sum,peak,stale,largest,len(data),total,blocked,full,aged,queued,repairs)
 last=now
 }""",
)
dst = out / "probe.go"
dst.write_text(s)
(out / "probe.json").write_text(json.dumps({"Replace": {str(src): str(dst)}}))
