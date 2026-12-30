"""Rebuild the 11 final and 30 impairment records from the archived runs."""
import csv
import re
import statistics
from collections import defaultdict
from pathlib import Path

root = Path(__file__).resolve().parent
raw = root / "source/raw"
groups = defaultdict(list)
rows = []
keys = "lanes flows upMbps Mbps idle loaded p95 samples started".split()
for file in [*sorted(raw.glob("*final-*.txt")), *sorted(raw.glob("xhttp6-impair-*.txt"))]:
    lines = file.read_text(encoding="utf-8").splitlines()
    for i, line in enumerate(lines):
        if not line.startswith("RESULT "):
            continue
        values = dict(re.findall(r"(\w+)=(\S+)", line))
        if "final-" in file.name:
            label = lines[i-1].removeprefix("=== ")
            groups[label.split(" run")[0]].append([float(values[k]) for k in keys[2:7]])
        else:
            label = next(s for s in lines[i+1:i+6] if s.startswith("RC=0 "))
        rows.append([file.name, label, *(values[k] for k in keys)])
assert len(rows) == len({r[-1] for r in rows}) == 41
assert sorted(map(len, groups.values())) == [2, 3, 3, 3]
with (root / "XHTTP6-review.csv").open("w", encoding="utf-8-sig", newline="") as f:
    writer = csv.writer(f, lineterminator="\n")
    writer.writerow("source label lanes flows up_Mbps down_Mbps idle_ms loaded_ms loaded_p95_ms samples started".split())
    writer.writerows(rows)
print("group | n | up | down | idle | loaded | loaded_p95")
for group, runs in groups.items():
    print(group, len(runs), *(f"{statistics.median(c):.2f}" for c in zip(*runs)), sep=" | ")
