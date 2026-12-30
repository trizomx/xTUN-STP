# XHTTP6 分层统计

当前分支：`research/xhttp6-bbr-fq`。测试均使用当前公开 XHTTP6 代码，未使用 1.6 源码。

## 统一环境

- VPS 2 vCPU；主机 BBR+fq。
- B 去程（手机→服务器）75 ms、回程 20 ms、上限 200 Mbps。
- A 双向 20 ms、上行上限 20 Mbps（另有说明除外）。
- 5 条下载流（单流测试除外）。
- xTUN 由 `serveTCP` + 六条 XHTTP lane + 客户端 `TCPReceiver` 组成。
- 所有测试没有人工丢包；B 的 TCP 路径、SNI、REALITY、Xray XHTTP 与裸 XHTTP 对照相同。

## 各层结果

| 层 | 测试 | 结果 | 说明 |
|---|---|---:|---|
| L0 | 裸 XHTTP，1 流 | 168.68 Mbps | 不经 WG/xTUN/A |
| L0 | 裸 XHTTP，6 流 | **197.13 Mbps** | 约打满 B 200 Mbps |
| L1 | 仅 WireGuard 直连，1 流（RTT 0） | 389.13 Mbps | 无 A/B RTT、无六路 xTUN，只是上限参考 |
| L1 | 仅 WireGuard 直连，6 流（RTT 0） | 380.01 Mbps | 关闭 xTUN proxy 后六流正常 |
| L1 | WG-only + lo netem 10 ms/方向（约 RTT20），1 流 | 145.37 Mbps | 本地 lo 延迟，近似值 |
| L1 | WG-only + lo netem 20 ms/方向（约 RTT40），1 流 | 90.71 Mbps | 本地 lo 延迟，近似值 |
| L1 | WG-only + lo netem 20 ms/方向（约 RTT40），6 流 | 83.76 Mbps | 六流没有聚合到 1 流的多倍 |
| L2 | xTUN，单 lane（服务端固定 lane0），1 流 | 55.75 Mbps | A_DELAY=20，pending512/age200 |
| L2 | xTUN，单 lane，5 流 | 88.33 Mbps | 队列 full 采样 39.7% |
| L3 | xTUN，六 lane，1 流 | 55.21 / 46.66 / 76.55 Mbps（一次 11.82） | 单流波动大；单 lane 与六 lane 接近 |
| L3 | xTUN，六 lane，5 流 | 多轮约 54–88 Mbps；A 10 Mbps 时最好 101.68 | A 20 Mbps 的多数轮没有更高 |
| L4 | xTUN，A_DELAY=0，5 流 | 90.66 Mbps | 对照 A_DELAY=20 为 78.78；注意 delay=0 同时绕过 A shaper |
| L5 | xTUN，ORDER_MS=0，5 流 | 26.65 Mbps | 重排完全关闭导致大量补发/丢帧 |
| L5 | xTUN，ORDER_MS=20/75/200 | 75.83 / 64.46 / 70.73 Mbps | 75ms 默认不是主要瓶颈；单轮波动 |
| L6 | 窗口参数（A10） | 基线 72.37 → pending512+age200 **101.68** | age 是单项最大收益；out/data 无叠加收益 |
| L7 | host BBR+fq vs CUBIC+fq_codel | 85.92 vs 78.80；80.16 vs 74.18 | 约 8–9%，host-wide 单轮 |

## 目前能得到的结论

1. **B/Xray/SNI/六条裸 XHTTP 并发不是瓶颈**：L0 六流 197 Mbps；L0 单流 168 Mbps。
2. **xTUN 是主要损失来源**：同样的 5 流、同一 B/C 路径，xTUN 多在 55–90 Mbps，A10 最好约 102 Mbps；裸 XHTTP 约 197 Mbps。
3. **A 路径不是唯一原因**：A_DELAY=0 约 90 Mbps，A20 约 79 Mbps；去掉 A 延迟只改善约 12 Mbps，仍远低于 L0。
4. **六路分发/重排也不是唯一原因**：单 lane 的一流/五流约 56/88 Mbps，和六 lane 没有数量级差异；完全关闭 orderQueue 反而崩到 26.65 Mbps。
5. **inner TCP/WG 对 RTT 非常敏感，是目前最大的待解释项**：WG-only 在 RTT 0 时约 380–389 Mbps；lo netem 10ms/方向时约 145 Mbps；20ms/方向时约 91 Mbps；同一 RTT40 下六流也只有约 84 Mbps，没有随流数聚合。xTUN 5 流约 55–90 Mbps，量级接近 RTT40 的 WG-only，而裸 XHTTP 六流约 197 Mbps。需要进一步拆分 inner TCP 的窗口/发送缓冲、WG 栈和 CPU。
6. **窗口/age 有明确收益但不是全部**：A10 下 age200+pending512 从 72 到 101 Mbps，仍远低于 197；out/data 和过大窗口没有叠加收益。
7. **BBR+fq 只有约 8–9% 影响**，不是主要瓶颈。

## P3 embedded inner stack 对照

为区分 inner TCP/WG 栈，使用 `inprocess-p3tcp-bbr` / `inprocess-p3tcp`（P3 内置 WG，mipstack TCP）在同一 VPS、B 数据延迟 20 ms、B 回程 20 ms、A 20 ms、A 上行 20 Mbps、源 150 Mbps、B 上限 200 Mbps 下测单条内层 TCP：

| 内层栈 | 吞吐 |
|---|---:|
| P3 embedded WG + BBR | **148.91 Mbps** |
| P3 embedded WG + CUBIC | 131.38 Mbps |
| Xray WG 内层（WG-only，约 RTT40） | 约 84–91 Mbps（单轮波动） |
| XHTTP6 五流 xTUN（约 RTT40） | 多数约 75–90 Mbps |

P3 embedded 路径仍是 UDP xTUN 回程，不是六路 XHTTP；但这条对照说明：**同样的 RTT/带宽条件下，P3 内置 WG 内层可以到约 149 Mbps，而 Xray WG 内层只有约 90 Mbps**。当前 XHTTP6 仍走 Xray WG 内层，这很可能是约 100 Mbps 上限的主要来源，而不是 B/XHTTP/A/BBR+fq。

需要注意：P3 内置路径的测试参数是 B 数据 20 ms、A 20 ms；它是内层栈对照，不是 XHTTP6 端到端。要把此结论用于 XHTTP6，需要进一步验证 XHTTP6 外层是否能让 P3 embedded WG 作为后端，或为什么 XHTTP6 旧六路必须使用 Xray WG 内层。

## XHTTP6 外层 + P3 embedded WG 原型

在 `research/xhttp6-bbr-fq` 的实验副本中做了一次原型：

- 服务端 `serveTCP` 从原来的 `net.DialUDP` 外部 Xray WG，改为 `openBackend()`；
- 服务端使用 P3 `-embedded-config`，mipstack 内层 congestion control = BBR；
- 为本地实验，允许测试目标 192.0.2.1，并给 loopback 加 192.0.2.1/32；
- XHTTP6 外层、六条 XHTTP lane、客户端 `TCPReceiver` 均不变；
- 测试条件：A 20 ms、A 上行 20 Mbps；B 去程 75 ms、回程 20 ms、B 200 Mbps；5 条下载流。

结果：

```
RESULT ... upMbps=9.081 delay=20 flows=5 ... Mbps=151.46 loaded=93.71 p95=103.26 ... lanes=XHTTP6_6
```

**XHTTP6 外层 + P3 embedded WG + BBR 达到 151.46 Mbps。** 同一轮 XHTTP6 外层 + Xray WG 只有约 75–90 Mbps；裸 XHTTP 六流约 197 Mbps。

这说明：

- XHTTP6 外层和六条 XHTTP lane 不是 100 Mbps 的硬上限；
- 当前 XHTTP6 生产代码 `serveTCP` 硬编码 `net.DialUDP` 到外部 Xray WG，无法直接使用 P3 embedded WG；
- 只要内层换成 P3 embedded WG/BBR，XHTTP6 可以到 150 Mbps 以上。

注意：这是实验副本，不是 1.6 源码；目标使用本地测试地址和 loopback alias，B 路径是用户指定的 75/20 模拟，不是真机；服务端默认 pending/age 未另做优化。该原型尚未接入正式部署。

## XHTTP6 + embedded WG 优化矩阵（2026-12-30）

在 XHTTP6+embedded WG 原型上继续测 `EMBED_CC` 和 `pending/age` 参数。条件：B 去程 75 ms、回程 20 ms、B 上限 200 Mbps；A 20 ms；5 条下载流；无人工丢包；每格 3 轮。

### A 上行 20 Mbps

| 内层 CC | pending/age | 吞吐（3 轮） | 上行 Mbps | 满载 P95 |
|---|---|---:|---:|---:|
| BBR | 128 / 55（默认） | 152.59–153.58 | 9.15–9.21 | 101.9–103.9 ms |
| BBR | 512 / 200 | **183.62–184.50** | 11.11–11.23 | 121.6–122.9 ms |
| CUBIC | 128 / 55 | 139.27–140.28 | 10.14–10.36 | 112.1–178.1 ms |
| CUBIC | 512 / 200 | 179.98–180.85 | 13.56–14.91 | 147.0–192.7 ms |

### A 上行 10 Mbps（用户链路）

| 内层 CC | pending/age | 吞吐（3 轮） | 上行 Mbps |
|---|---|---:|---:|
| BBR | 128 / 55 | 128.38–134.02 | 7.69–8.01 |
| BBR | 512 / 200 | **166.90–167.33** | 10.006–10.030（已触顶） |

### A 上行 30 Mbps

| 内层 CC | pending/age | 吞吐（3 轮） |
|---|---|---:|
| BBR | 512 / 200 | 182.46–184.94 |

结论：

1. **默认 pending/age 下，embedded BBR 可到约 153 Mbps（A20）**；CUBIC 默认约 140 Mbps。
2. **pending 512 / age 200 下，embedded BBR 约 184 Mbps（A20）、约 167 Mbps（A10）**；A20/A30 结果几乎相同，说明约 184 Mbps 不是 A 上行限制。
3. **约 184 Mbps 可能已接近 B 200 Mbps 上限**：应用层 184 Mbps 加上 WG/xTUN/XHTTP 封装开销后，线上速率接近 200 Mbps。A30 不再上升，支持这个解释。
4. A 10 Mbps 下调大窗口后 A 上行已触顶（约 10.0 Mbps），如果要在该链路稳定超过约 167 Mbps，需要更高 A 上行或减少 ACK/控制流量。
5. 默认参数延迟更低；调大窗口把 A20 的满载 P95 从约 102 ms 提到约 122 ms，属于吞吐/延迟取舍。


## 生产接入要点（原型）

本轮实验只需两处实验性改动，正式接入时建议做成可选配置而不是替换：

1. `cmd/xtund/tcp.go` 的 `serveTCP` 当前硬编码 `net.DialUDP("udp", nil, backend)`；把它改成 `openBackend()` 后，带 `-embedded-config` 的 xtund 就能让 XHTTP6 使用内置 WG，未配置时仍走外部 Xray WG。`openBackend()` 在 `embedded.go` 里已经按 `wgSettings` 是否存在决定走嵌入式还是外部 UDP。
2. `cmd/xtund/embedded.go` 默认已用 `mipstack.CongestionControlBBR`；实验室用 `EMBED_CC` 环境变量覆盖做 CUBIC 对照，该覆盖不应进入正式版。
3. `embeddedSlots` 容量为 4：每个 `serveTCP`（即每个 XHTTP6 会话）会创建一个 embedded WG 实例；正式版需要评估并发会话数并调整，或按会话生命周期复用。
4. 正式版不要保留实验室的 `192.0.2.1` 例外和 loopback alias；`publicTarget()` 的保留地址过滤需要保持。
5. XHTTP6 客户端配置里的 WG peer 必须与服务端 embedded WG 凭据匹配；XHTTP 外层（SNI/REALITY/端口）不需要改。


## 正式代码改动与最终测试（2026-12-30）

分支 `research/xhttp6-bbr-fq` 已落实以下改动：

- `cmd/xtund/tcp.go`：`serveTCP` 从 `net.DialUDP("udp", nil, backend)` 改为 `openBackend()`；新增 `-tcp-pending`（默认 128）和 `-tcp-age`（默认 55，单位 ms）两个参数。
- `cmd/xtund/embedded.go`：`embeddedSlots` 并发槽位从 4 提到 16。
- `cmd/xtund/main.go`：解析并应用上述两个参数。

最终测试使用**正式构建的服务端**（仅测试目标 192.0.2.1 过滤用 overlay 放开），XHTTP6 外层、六路、客户端 `TCPReceiver` 未改；B 去程 75 ms、回程 20 ms、B 上限 200 Mbps、A 20 ms、5 条下载流、无丢包、host BBR+fq：

| 配置 | A 上行 | 吞吐 | 备注 |
|---|---:|---:|---|
| embedded BBR，512/200 | 10 Mbps | 163.30–166.91 Mbps | 上行约 9.97–10.0（触顶） |
| embedded BBR，512/200 | 20 Mbps | 182.43–184.61 Mbps | 上行约 10.9–11.1 |
| embedded BBR，默认 128/55 | 20 Mbps | 151.62–152.17 Mbps | 上行约 9.1 |
| 外部 Xray WG，512/200 | 20 Mbps | 83.07–84.07 Mbps | 对照，确认未回退 |

结论：

1. 正式代码 + embedded WG + `-tcp-pending 512 -tcp-age 200` 在 A10 达到约 **163–167 Mbps**，在 A20 达到约 **182–185 Mbps**；默认参数在 A20 约 **152 Mbps**。
2. 外部 Xray WG 仍约 83–84 Mbps，说明 `openBackend()` 在无 `-embedded-config` 时正确回退，未破坏旧路径。
3. A10 下约 167 Mbps 已受 A 上行 10 Mbps 限制；A20 下约 184 Mbps 接近 B 200 Mbps 上限（含封装开销）。
4. 测试全部通过 `XHTTP6_6`、`PASS`；VPS 实验目录已清理，zram 保留、swap 关闭。

## 下一步分层统计

优先级：

1. **修好 WG-only 六流 harness**，并给 WG-only 加 20/40 ms RTT，直接测 inner TCP/WG 在目标 RTT 下的上限。
2. 在 xTUN 内分别统计：
   - inner TCP 的 `SendBufferCapacity`/`ReceiveBufferCapacity`、rwnd、重传；
   - `serveTCP` 每 lane pending/ack age；
   - `TCPReceiver` order wait/迟到/补发；
   - CPU（raw、WG-only、xTUN 三组）。
3. 如果 inner TCP 上限本身在 50 Mbps 左右，先调 inner TCP 缓冲/拥塞控制；如果 inner TCP 上限很高而 xTUN 仍低，则查 `serveTCP`/`TCPReceiver` 的逐帧处理、CPU 和 lane ACK 反馈。
4. 当前先不要继续盲目扩大 out/data 或加大 A 上行；这些已经证明不是主要因素。
