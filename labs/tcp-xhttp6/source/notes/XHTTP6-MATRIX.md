# XHTTP6 优化尝试矩阵

分支：`research/xhttp6-bbr-fq`。基于当前公开 `research/tsubasa-split @ e9a6469` 的 XHTTP6 代码，没有使用 1.6 源码/APK。

## 测试环境

- VPS：Debian x86_64，2 vCPU，约 948 MiB 内存；临时 zram 512 MiB 常驻、swap 按需，测试后关闭。
- 主机 TCP 状态：`net.ipv4.tcp_congestion_control=bbr`，`net.core.default_qdisc=fq`，默认 IPv4 出口 `root fq`（VPS 原本已经是这样）。
- `labs/window-audit`：
  - A：双向 20 ms，A 上行上限 10 Mbps；
  - B：手机→服务器 75 ms，服务器→手机 20 ms，B 上限 200 Mbps；
  - 5 条下载流 + 一条回显流；
  - 当前 XHTTP6 生产代码（六路，`serveTCP`/`TCPReceiver`）；
  - 无人工丢包；
  - 同一台 VPS 上运行 client、Xray、B 转发器、server，因此 host BBR/fq 影响所有本机 TCP，不是 C 单侧隔离条件。

矩阵通过 Go overlay 参数化 `serveTCP` 的 `pending`、`age`、`out`、`data`，不改正式代码。

## 进程表与结果

| 步骤 | 变更 | pending | age | out | data | 下载 Mbps | 结论 |
|---:|---|---:|---:|---:|---:|---:|---|
| 1 | 当前生产基线 | 128 | 55 | 160 | 256 | 72.37 | 基线 |
| 2 | 只增大 pending | 512 | 55 | 160 | 256 | 72.23 | 无明显收益 |
| 3 | 只增大 age | 128 | 200 | 160 | 256 | 97.39 | 明显提升 |
| 4 | 只增大 out/data | 128 | 55 | 1024 | 2048 | 84.21 | 有提升但出现丢帧/aged 采样 |
| 5 | pending + age | 512 | 200 | 160 | 256 | **101.68** | 当前最好 |
| 6 | pending + out/data | 512 | 55 | 1024 | 2048 | 88.40 | 不如步骤 5 |
| 7 | pending + age + out/data | 512 | 200 | 1024 | 2048 | 85.58 | 没有叠加收益 |
| 8 | 大窗口组合 | 1024 | 1000 | 2048 | 4096 | 82.40 | 过大无收益，队列风险增加 |
| 9 | A 上行提高到 20 Mbps（pending 512/age 55） | 512 | 55 | 160 | 256 | 63.50 | 不升反降 |
| 10 | A 上行提高到 50 Mbps（pending 512/age 55） | 512 | 55 | 160 | 256 | 66.02 | 不升反降 |
| 11 | 单条下载流（512/200，默认 out/data） | 512 | 200 | 160 | 256 | 66.29 | 多流聚合仍优于单流 |
| — | 主机 BBR+fq vs CUBIC+fq_codel（128/55） | 128 | 55 | 160 | 256 | 85.92 / 78.80 | 约 8-9%；host 级，单轮 |
| — | 主机 BBR+fq vs CUBIC+fq_codel（512/200） | 512 | 200 | 160 | 256 | 80.16 / 74.18 | 约 8%；host 级，单轮 |

以上大多为单轮，VPS 两核共享，波动明显；不能把 8-9% 这类差异当成稳定收益。

## 结论

1. 在 B 去程 75 ms、A 10 Mbps、无丢包、5 流条件下，**单纯增大 pending 无收益，age 从 55 改为 200 ms 是单项收益最大的改动**；`pending=512 + age=200` 当前最好，约 **101.7 Mbps**，比基线 72.4 高约 40%。
2. 同步增大 out/data 没有得到额外收益，过大窗口反而出现排队/流失；不建议无脑扩大所有队列。
3. A 上行从 10 提高到 20/50 Mbps 不改善，当前瓶颈不在 A 的 10 Mbps。
4. BBR+fq 相对 CUBIC+fq_codel 只有约 8-9%（host-wide 测试），不能解释手机 2.5 Mbps，也不能把 XHTTP6 从 100 推到 150。
5. **VPS 上当前 XHTTP6 最好约 102 Mbps，仍未达到 150 Mbps**；手机实际约 2.5 Mbps 在 VPS 上没有被复现，说明真机还存在 VPS lab 未覆盖的差异。

## 六条裸 XHTTP 对照（已完成）

在同一 VPS、同一 B 路径（手机→服务器 75 ms、回程 20 ms、B 200 Mbps）、同一 SNI/REALITY/Xray 下，用六个独立 VLESS/XHTTP 客户端直接访问 TCP 目标，不经过 xTUN、WG、xtund、`serveTCP` 或 `TCPReceiver`：

| 流数 | 裸 XHTTP 吞吐 |
|---:|---:|
| 1 | 168.68 Mbps |
| 6 | **197.13 Mbps** |

同一次客户端测试里的 xTUN XHTTP6（A 20 Mbps、pending 512、age 200、5 条下载流）只有约 54–85 Mbps（多轮）。因此：

- B 的 TCP 路径、SNI、Xray XHTTP 单连接和六条并发能力本身可以到约 197 Mbps；
- **xTUN 六路路径及其 WG/内层 TCP/A/serveTCP/TCPReceiver/CPU 开销是当前主要瓶颈**；
- 仅靠主机 BBR/fq、`age`/pending 调整和 A 上行提高，无法把 xTUN 路径拉到裸 XHTTP 的水平。

## 未完成/未验证的可能项

这些没有在本轮 VPS 上完成，不能当作已排除：

- xTUN 路径内的具体分层瓶颈：WG/内层 TCP、A 上行 ACK、`serveTCP` 调度、`TCPReceiver`、CPU 的定量拆分；需要在 xTUN 内做分层对照和每 lane 监控。
- 六路实际每 lane 的连接数、RTT、ACK 延迟、重传；当前只有总吞吐。
- 客户端 `orderQueue` 的 75 ms/2048 等待、192 字节小包旁路对真实多路乱序的影响。
- mipstack/客户端 TCP 的实际 `SendBufferCapacity`、`ReceiveBufferCapacity`、`rwnd/cwnd`；默认发送 256 KiB 是否在真机上未增长。
- `TCPReceiver` 的 LaneAck 5 ms、`serveTCP` 跨路补发预算/条件在真实公网丢包下的行为。
- `fair6`/`repair` 动态调度（labs 研究实现尚未移植到生产 `cmd/xtund/tcp.go`）。
- `returnSNI` 可配置、多 SNI/多 B 入口；固定 `aws-br-cdn.kwai.net` 的单点问题。
- 手机 CPU、Android 端 Mihomo/xtund、B 的 Realm/CPU、六路并发时 B 的真实表现。
- 在真实公网分别测试 45 ms/75 ms、丢包、IPv4/IPv6 和 1.6/旧版组合。

## 下一步建议

优先级从高到低：

1. 先在真机上确认：单 XHTTP 150 是同一 B→C 路径的**单条**结果；再测**六条并发裸 XHTTP**，以及六路 xTUN 的每路 RTT/ACK/重传。若六条裸 XHTTP 也上不去，问题在 B/Xray/手机并发，不应继续改 xTUN 协议。
2. 将 `age` 改为自适应（例如 `max(55ms, 2×RTT)`）并保留较大 pending；用本次矩阵的 512/200 作为实验基线。
3. 移植 `fair6`/`repair` 调度，测试 client `orderQueue` 和 TCP buffer。
4. 只有在前两项都正常后，才考虑动态 out/data、批量 I/O、SNI 可配置和多入口。
5. 手机 2.5 Mbps 与 VPS 102 Mbps 的差距必须用真机 CPU/每 lane 统计/丢包/路径数据解释，不能只靠 VPS 继续调参。

## 原始日志

- `.lab/results/window-audit-vps-matrix-*.txt`
- `.lab/results/window-audit-vps-matrix-a20a50-*.txt`
- `.lab/results/window-audit-vps-matrix-results.csv`
- `.lab/results/window-audit-vps-bbr-fq-*.txt`
