import csv
from collections import defaultdict
from pathlib import Path
from statistics import median

root = Path(__file__).parent
groups = defaultdict(list)
import itertools
for row in itertools.chain.from_iterable(csv.reader(path.read_text().splitlines()) for path in sorted((root / "results").glob("*.csv"))):
    assert len(row) in (21,26), row
    mode, scene, streams = row[:3]
    values = list(map(float, row[3:]))
    assert values[4] + values[5] == 120
    assert values[0] > 0 and values[16] > 0, row
    if scene in ("all", "cut"):
        assert values[12] == values[13] == (12 if scene == "all" else 4), row
    if scene == "loss":
        assert values[15] > 0, row
    groups[streams, scene, mode].append(values)

print("| 下载数 | 场景 | 模式 | 轮数 | 有效 Mbps | 请求 P50 ms | P95 ms | P99 ms | 最差 P95 ms | 未回 / 总请求 | 排队 P95 ms | 补发 % | 重建成功 / 检出断开 | 最慢重建 ms |")
print("|" + "---|"*14)
for key, rows in sorted(groups.items()):
    def col(i):
        return [r[i] for r in rows]
    def med(i):
        return f"{median(col(i)):.3f}".rstrip("0").rstrip(".")
    def total(i):
        return int(sum(col(i)))
    nums = [len(rows), *map(med, [0,1,2,3]), int(max(col(2))), f"{total(5)} / {120*len(rows)}", med(6), med(8), f"{total(13)} / {total(12)}", int(max(col(14)))]
    print("| " + " | ".join(map(str, [*key, *nums])) + " |")
