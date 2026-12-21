from pathlib import Path
import csv,statistics,sys
from collections import defaultdict
rows=defaultdict(list)
for line in csv.reader(open(Path(sys.argv[1]) if len(sys.argv)>1 else Path(__file__).parent/'results/raw.csv')):
    assert len(line) in (16,18), line
    rows[tuple(line[:4])].append([float(x) for x in line[4:]])
print('|反向 ms|丢包|方案|负载 Mbps|轮数|有效 Mbps|P50 ms|P95 ms|P99 ms|副本 %|分配前 P95 ms|最差 P95 ms|最多未到|最大序号落后|窗口拒绝数 / 检查轮数|')
print('|'+'---|'*15)
for key,rs in sorted(rows.items()):
    medians=[statistics.median(r[i] for r in rs) for i in [1,2,3,4,6,9]]
    samples=[r for r in rs if len(r)==14]
    gap=max((int(r[12]) for r in samples),default='—')
    rejects=sum(int(r[13]) for r in samples)
    print('| '+' | '.join(map(str,[*key,len(rs),*[round(v,2) for v in medians],max(r[3] for r in rs),int(max(r[7] for r in rs)),gap,f'{rejects} / {len(samples)}' if samples else '—']))+' |')
