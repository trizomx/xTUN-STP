"""Verify the raw run matrix before printing any aggregates."""
from pathlib import Path
import csv,sys
from statistics import mean

folder = Path(sys.argv[1]) if len(sys.argv)>1 else Path(__file__).parent / 'results/auth'
rows = list(csv.reader((folder/'soak.csv').read_text().splitlines()))
assert [r[1] for r in rows] == ['none','loss','cut','all','silent']
cases = {}
for line in (folder/'soak.log').read_text().splitlines():
    parts=line.split()
    if not parts:
        continue
    if parts[0]=='startup_ms':
        case={'startup':int(parts[1]),'windows':[], 'probe':[]}
    elif parts[0]=='window':
        case['windows'].append(list(map(float,parts[1:])))
    elif parts[0]=='silent_drops':
        case['silent']=int(parts[1])
    elif parts[0]=='probe_at_fault':
        case['probe'].append(int(parts[2]))
    elif parts[0]=='feedback':
        assert 0<int(parts[-1])<=int(parts[-3])
        cases[parts[2]]=case
    elif 'XHTTP uplink bytes' in line:
        assert int(parts[-1])>1000

assert len(cases)==5
for row in rows:
    assert len(row)==26 and row[0]=='repair' and row[2]=='5'
    _,scene=row[:2]
    case=cases[scene]
    size=1200 if scene in ['none','loss'] else 120
    assert int(row[7])+int(row[8])==size and float(row[3])>0
    assert len(case['windows'])==size//100 and int(row[15])==int(row[16])
    if scene=='loss':
        assert int(row[18])==60
    if scene=='silent':
        assert case['silent']>0
    if scene in ('cut','all'):
        assert len(case['probe'])==2 and int(row[16])=={'cut':4,'all':12}[scene]

print('|场景|启动 ms|下载 Mbps|P50 ms|P95 ms|P99 ms|未回 / 计划|成功重建 / 断开|最慢重建 ms|')
print('|'+'---|'*9)
for row in rows:
    name=row[1]
    print('|', ' | '.join(map(str,[name,cases[name]['startup'],*row[3:7],f"{row[8]} / {int(row[7])+int(row[8])}",f"{row[16]} / {row[15]}",row[17]])),'|')
for name in ('none','loss'):
    windows=cases[name]['windows']
    print(f'\n### {name} 分段\n')
    print('|测量秒|Mbps|回显数|P95 ms|P99 ms|存活堆 MiB|Go 协程|描述符|')
    print('|'+'---|'*8)
    for vals in windows:
        print('|',' | '.join(f'{v:g}' for v in vals),'|')
    for label,sub in [('前 15 秒',windows[:3]),('后 15 秒',windows[-3:])]:
        print(f'\n{label}平均下载 {mean(w[1] for w in sub):.2f} Mbps，平均存活堆 {mean(w[5] for w in sub):.2f} MiB。')
print()
for name in ('cut','all','silent'):
    print(name, '按故障时刻安排的探针 RTT', cases[name]['probe'],'ms。')
print('silent 人为丢弃的下行段数', cases['silent']['silent'],'。')
