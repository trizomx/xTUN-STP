"""Summarize the paired 6 second fixtures."""
import csv
import statistics
from pathlib import Path
rows = list(csv.DictReader(Path(__file__).with_name("results.csv").open()))
assert len(rows)==42
print("|模式|注入丢包|版本|剩余丢包|100 ms 内交付|请求次数|回程字节倍数|")
print("|---|---:|---|---:|---:|---:|---:|")
for burst in ("false","true"):
    for loss in ([0,5,10,15] if burst=="false" else [5,10,15]):
        for v in ("p3-bbr","v16"):
            group=[r for r in rows if r["variant"]==v and int(r["loss_pct"])==loss and r["burst"]==burst]
            assert len(group)==3
            def med(field):
                return statistics.median(float(x[field]) for x in group)
            name="连续" if burst=="true" else "随机"
            print(f'|{name}|{loss}%|{v}|{med("residual")/300:.3f}%|{med("under100ms")/300:.3f}%|{med("requests"):.0f}|{med("wire_ratio"):.3f}|')
