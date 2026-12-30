import csv
import sys
import statistics as stats
from pathlib import Path

source = Path(sys.argv[1]) if len(sys.argv)>1 else Path(__file__).with_name("results.csv")
rows = list(csv.DictReader(source.open()))
assert len(rows) == 8
for cap in (1, 32):
    group = [r for r in rows if int(r["cap"]) == cap]
    assert sorted(int(r["pair"]) for r in group) == [1, 2, 3, 4]
    def values(k):
        return [float(r[k]) for r in group]
    for r in group:
        assert int(r["sent"]) == 75000
        assert 0 < int(r["largest"]) <= cap
        assert int(r["calls"]) <= int(r["frames"]) <= cap * int(r["calls"])
        pre = int(r["sent"]) - int(r["original_at_b"])
        if pre != sum(int(r[k]) for k in ["xtund_wg_drops", "xray_udp_drops", "b_drops"]):
            print("Inspect pre-B counters", cap, r["pair"])
        if int(r["original_at_b"]) - int(r["link_residual"]) != int(r["unique"]):
            print("Inspect delivery counters", cap, r["pair"])
    print("cap", cap, "mean goodput", stats.mean(values("goodput_mbps")),
          "loss %", 100-sum(values("unique"))/3000,
          "median p95", stats.median(values("p95_ms")),
          "under 100 ms %",sum(values("under100ms"))/3000,
          "mean batch",sum(values("frames"))/sum(values("calls")))
    print("total pre-B missing",300000-sum(values("original_at_b")),
          "client socket drops",sum(values("client_drops")),
          "link residual",sum(values("link_residual")))
    print("goodput",values("goodput_mbps"),"largest",values("largest"),
          "queue samples",values("queue_sample_peak"))
