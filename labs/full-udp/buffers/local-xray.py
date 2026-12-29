#!/usr/bin/env python3
"""Only for the test harness's temporary loopback config."""
import json,os,sys
from pathlib import Path
p=Path("config.json")
assert sys.argv[1:]==["run","-c","config.json"]
cfg=json.loads(p.read_text())
assert all(i["listen"]=="127.0.0.1" for i in cfg["inbounds"])
if os.environ.get("XRBUF")=="1":
    out=next(o for o in cfg["outbounds"] if o["tag"]=="echo")
    out["streamSettings"]={"sockopt":{"customSockopt":[dict(system="linux",network="udp",level="1",opt="8",type="int",value="524288")]}}
    p.write_text(json.dumps(cfg))
os.execv(os.environ["REAL_XRAY"],["xray",*sys.argv[1:]])
