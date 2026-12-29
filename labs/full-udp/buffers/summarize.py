"""Check packet counts and pool equal-sized trials, separately by option."""
import csv
import statistics
import sys

rows = list(csv.DictReader(sys.stdin))
assert len(rows) == 15
print("case  goodput(mean)   pre_loss%  missing%  p95(median)  under100%   drops(Xray/xtund/client)   rate_range")
for mode in ("b000","b100","b010","b110","b111"):
    group = [r for r in rows if r['case']==mode]
    assert sorted(r['round'] for r in group)==['1','2','3']
    for r in group:
        assert int(r['sent']) == 75000
        assert all(int(r[k])>=0 for k in ('xray_udp_drops','xtund_wg_drops','b_drops','client_drops'))
        count = int(r['original_at_b'])
        if count + sum(int(r[k]) for k in ('xray_udp_drops','xtund_wg_drops','b_drops')) != 75000 or count-int(r['unique']) != int(r['link_residual']):
            print('Check counters',mode,r['round'])
    def total(k):
        return sum(int(r[k]) for r in group)
    speed=[float(r['goodput_mbps']) for r in group]
    p95=statistics.median(float(r['p95_ms']) for r in group)
    print(mode,round(statistics.mean(speed),2),round(100-total("original_at_b")/2250,2),
          round(100-total("unique")/2250,2),p95,round(total('under100ms')/2250,2),
          [total(k) for k in ('xray_udp_drops','xtund_wg_drops','client_drops')],min(speed),max(speed))
