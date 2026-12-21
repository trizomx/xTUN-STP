from collections import defaultdict
from statistics import median
import csv, pathlib, sys
groups=defaultdict(list)
for row in csv.reader(open(pathlib.Path(__file__).parent / 'results' / (sys.argv[1] if len(sys.argv)>1 else 'raw.csv'))):
    assert len(row)==13,row
    groups[tuple(row[:4])].append(list(map(float,row[4:])))
print('| ACK ms | 丢包 | 策略 | 目标 Mbps | 轮数 | 握手 ms | 有效 Mbps | P50 ms | P95 ms | P99 ms | 迟到 % | 副本 % | 最多未到 |')
print('|'+'---|'*13)
for key,rows in sorted(groups.items()):
    print('| '+' | '.join([*key,str(len(rows)),*[f'{median(c):.2f}' for c in list(zip(*rows))[:7]],str(int(max(r[7] for r in rows)))])+' |')
