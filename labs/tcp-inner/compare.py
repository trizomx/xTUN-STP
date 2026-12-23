from collections import defaultdict
import csv
from pathlib import Path
from statistics import median
import sys

for path in sys.argv[1:]:
    groups = defaultdict(list)
    for row in csv.reader(Path(path).read_text().splitlines()):
        assert len(row)==26, row
        mode, scene, flows = row[:3]
        values = list(map(float, row[3:]))
        assert values[4]+values[5]==120 and values[0]>0
        if scene=="loss":
            assert values[15]==6, row
        if scene in ("cut","all"):
            assert values[12]==values[13]==(4 if scene=="cut" else 12),row
        groups[mode,scene,flows].append(values)
    print("###",Path(path).stem)
    print()
    print("| 模式 | 场景 | 下载数 | 轮数 | Mbps | RTT P50 | P95 | P99 | 最差 P95 | 补发 % | 跳过帧数 | 序号重叠 % | 未回请求 | 恢复 / 断开 |")
    print("|"+"---|"*14)
    for key,rows in sorted(groups.items()):
        def med(i):
            return round(median(r[i] for r in rows),3)
        def total(i):
            return int(sum(r[i] for r in rows))
        repeats = round(100*total(19)/total(18),3) if total(18) else '—'
        print('| '+' | '.join(map(str,[*key,len(rows),*map(med,[0,1,2,3]),int(max(r[2] for r in rows)),med(8),med(20),repeats,total(5),f'{total(13)} / {total(12)}']))+' |')
    print()
