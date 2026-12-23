"""Check archived run counts, injection, TCP probes, reconnection and report volume."""
from pathlib import Path
import csv
from collections import Counter
from statistics import median

base = Path(__file__).parent/'results'
def load(rel, count):
    rows=list(csv.reader((base/rel).read_text().splitlines()))
    assert len(rows)==count,rel
    for r in rows:
        assert len(r)==26 and float(r[3])>0 and r[7:9]==['120','0'],r
        assert int(r[18])==(6 if r[1]=='loss' else 0),r
        expected={'cut':4,'all':12}.get(r[1],0)
        assert int(r[15])==int(r[16])==expected,r
    print(rel, len(rows), 'runs',sum(int(r[7]) for r in rows),'probes')
    return rows

matrix=load('diagnosis/matrix.csv',18)
assert Counter((r[0],r[1]) for r in matrix)==Counter({(name,case):3 for name in ['tuned','repair','hold'] for case in ['none','loss']})
load('chain/wg.csv',7)
for key,log,num in [('xhttp','uplink',11),('batch','batch',8),('recheck','recheck',6)]:
    rows=load('chain/'+key+'.csv',num)
    lines=(base/'chain'/(log+'.log')).read_text().splitlines()
    traffic=[x.split() for x in lines if 'XHTTP uplink bytes' in x]
    assert len(traffic)==len(rows)
    for line,r in zip(traffic,rows):
        assert line[:3]==r[:3] and int(line[-1])>1000
    if key!='xhttp':
        stats=[x.split() for x in lines if x.startswith('feedback ')]
        assert len(stats)==len(rows)
        for line,r in zip(stats,rows):
            assert line[1:4]==r[:3] and 0<int(line[-1])<=int(line[-3])
        print('feedback frames, records',sum(int(x[-3]) for x in stats),sum(int(x[-1]) for x in stats))
    for scene in ['none','loss']:
        mask=[i for i,r in enumerate(rows) if r[:2]==['repair',scene]]
        assert len(mask)==3
        if key!='xhttp':
            frames=sum(int(stats[i][-3]) for i in mask)
            reports=sum(int(stats[i][-1]) for i in mask)
            print(key,scene,'feedback frame count',frames,'records',reports,'feedback bytes per frame',round(19*reports/frames,3))
        print(key,scene,'median uplink bytes',median(int(traffic[i][-1]) for i in mask))
