from pathlib import Path
import csv
import statistics as st

with Path(__file__).with_name("results.csv").open() as f:
    rows=list(csv.DictReader(f))
assert len(rows)==8
for mode in ('external','internal'):
    group=[r for r in rows if r['mode']==mode]
    assert {r['pair'] for r in group}=={'1','2','3','4'}
    def values(key):
        return [float(r[key]) for r in group]
    assert all(x==75000 for x in values("sent"))
    assert all((x==-1)==(mode=='internal') for x in values("xtund_wg_drops"))
    print(mode,'mean',st.mean(values('goodput_mbps')),'loss',100-sum(values('unique'))/3000,
          'p95 median',st.median(values('p95_ms')),'<100ms',sum(values('under100ms'))/3000)
    print('throughput',values('goodput_mbps'),'p95',values('p95_ms'))
    for r in group:
        missing=int(r['sent'])-int(r['original_at_b'])
        unknown=missing-sum(max(0,int(r[k])) for k in ('source_socket_drops','xtund_wg_drops','b_drops'))
        print(r['pair'],'pre-B',missing,'unattributed',unknown,'residual',r['link_residual'])
