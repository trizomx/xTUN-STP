#!/usr/bin/env python3
"""Leave the generated WG peer to xtund. Xray handles only loopback XHTTP."""
import json
import os
import sys
from pathlib import Path

assert sys.argv[1:] == ['run', '-c', 'config.json']
config = json.loads(Path('config.json').read_text())
xhttp = config['inbounds'][1]
assert xhttp['protocol']=='vless' and xhttp['listen']=='127.0.0.1'
with open('only.json','x',opener=lambda path, flags:os.open(path,flags,0o600)) as out:
    json.dump({'inbounds':[xhttp], 'outbounds':[{'protocol':'freedom'}]},out)
os.execv(os.environ['REAL_XRAY'],['xray','run','-c','only.json'])
