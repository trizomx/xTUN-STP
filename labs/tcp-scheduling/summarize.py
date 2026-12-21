from pathlib import Path
from statistics import median
import collections,re
groups=collections.defaultdict(list)
for p in sorted(Path("results").glob("*.txt")):
    for line in p.read_text().splitlines():
        d={k:int(v) for k,v in re.findall(r"(\w+)=(\d+)",line)}
        if "policy" not in d: continue
        assert d["delivered"]==2000
        groups[d["scene"],d["policy"]].append(d)
print("|场景|策略|轮数|P50 ms|P95 ms|P99 ms|迟到占比|最大落后包数|额外副本占比|")
print("|---|---|---:|---:|---:|---:|---:|---:|---:|")
for (scene,pol),rows in sorted(groups.items()):
    def med(k):return median(d[k] for d in rows)
    sc=["不加停顿","仅流 0 停顿","两流同步停顿"][scene]
    name=["单流","轮发","轮发加补发","主备加补发"][pol]
    print(f"|{sc}|{name}|{len(rows)}|{med('p50_us')/1000:.1f}|{med('p95_us')/1000:.1f}|{med('p99_us')/1000:.1f}|{med('late')/20:.2f}%|{max(d['depth'] for d in rows)}|{med('extra')/20:.2f}%|")
