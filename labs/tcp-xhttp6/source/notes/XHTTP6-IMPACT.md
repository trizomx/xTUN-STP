# 1.6 UDP 优化对 XHTTP6 回程的影响分析

## 先给结论

**1.6 的 FEC/ARQ 优化对 XHTTP6 没有直接帮助。**

原因不是参数没调好，而是两条路径在代码里是分开的：

- UDP 回程：`link.NewEncoder` + `link.NewARQReceiver`/`link.Receiver`，有 XT4D 数据/校验片、FEC 解码、NACK、重传缓存、短重排。
- XHTTP6 回程：六条独立的 XHTTP/TCP 流，客户端走 `link.TCPReceiver`（`internal/link/tcp.go`），服务端走 `serveTCP`（`cmd/xtund/tcp.go`）；TCP 自己负责可靠传输和重传，上层另做跨路补发和有序交付。它**不使用 FEC/ARQ 参数，也不解析 1.6 的 FEC 优化路径**。

具体证据：

- 客户端 XHTTP 分支：`core/adapter/transport.go:177-180` 只给服务端发送 `{"transport":"xhttp6-v2"}`，不发送 fec/arq 配置。
- 服务端分派：`cmd/xtund/main.go:75-82` 看到 `transport` 就直接 `serveTCP`，不会进入 87 行开始的 `ParseOptions(fields["fec"])` 和 `NewEncoder`/`NewARQReceiver` 逻辑。
- XHTTP6 自己的数据路径：`internal/link/tcp.go:83-197` 的 `TCPReceiver` 接收六路 Payload，使用 `internal/link/tcp.go:199-254` 的 `orderQueue` 做 75 ms/2048 序号重排；`cmd/xtund/tcp.go:207-346` 在服务端做跨路补发（55 ms 未确认、两条其他路领先 8 ms 等条件）。这条路径没有 Reed-Solomon 编码/解码，也没有 NACK/缓存重发。

因此 1.6 的仿真表（随机/连续丢包、FEC/ARQ 请求、回程字节倍数）只代表 UDP 回程，不能外推到 XHTTP6。

## 逐项判断

| 1.6 优化 | 对 XHTTP6 的作用 | 原因 |
|---|---|---|
| 2 秒反馈 + 上升立即/下降 0.65:0.35 平滑 | 无 | XHTTP6 没有自动 FEC 控制器；服务端 `serveTCP` 不做 FEC 自适应 |
| 丢包 7.5% → 10+3、受 max-overhead 限制 | 无 | XHTTP6 没有校验片；TCP 流自身负责重传 |
| 去掉 RTT 单次变化导致的校验比例骤降 | 无 | 同上 |
| 接收端从校验包读取实际组大小 | 无 | XHTTP6 没有校验包/组概念 |
| 已有校验覆盖缺口先等一轮、混合解码 | 无 | XHTTP6 没有 FEC 解码；跨路补发由 `cmd/xtund/tcp.go` 自行决定 |
| 首轮失败再逐包请求、沿用重传上限 | 无 | XHTTP6 的补发机制是 TCP 重传 + 跨路调度，不是这条 ARQ |
| 混合恢复计入 FEC 统计 | 无 | XHTTP6 没有 FEC 统计 |
| 客户端 ARQ 时 1–5 ms 短重排 | 不直接适用 | XHTTP6 已有自己的 75 ms/2048 重排；1.6 的短重排是按 UDP ARQ 设计的 |
| UDP 一次向 WG 交付最多 32 包 | 有条件可复用 | `returnBind` 当前 `BatchSize()=1`；若实现为 `returnBind` 通用批量交付，XHTTP6 可共享；若 1.6 只按 UDP 分支开启，则 XHTTP6 无变化 |
| 默认保留 P3-BBR | 不是 1.6 的新优化 | P3-BBR 改的是内层 WG 的 mipstack TCP 与 C 的主机默认 BBR/fq；它可作为整个环境的基线，但不属于 1.6 的 UDP FEC/ARQ |

## 为什么 XHTTP6 不需要同样做 FEC

XHTTP6 的六路是六条 TCP 连接。每条 TCP 流本身已经提供：

- 丢包重传；
- 流内有序；
- 拥塞控制（由主机 TCP 实现）。

XHTTP6 额外的问题并不是“单条流内丢包无法恢复”，而是：

1. 六条 TCP 流之间的到达顺序不同，导致跨流乱序；
2. 某条慢流会拖慢整体有序交付（`orderQueue` 等 75 ms）；
3. 服务端已有跨路补发，把一条流上过久未确认的帧搬到另一条流（`cmd/xtund/tcp.go:322-346`）；
4. 客户端有 6 条 XHTTP/TCP 的额外 CPU/内存/协议栈开销。

如果在 XHTTP6 上再加 FEC，会和 TCP 的重传重复，增加字节和 CPU，还可能破坏有序/补发逻辑；因此 1.6 的 FEC 设计不应该直接移植到 XHTTP6。

## 有几项“思路”可以研究，但不是 1.6 的现成收益

### 1. 批量向 WireGuard 交付

当前 `core/adapter/bind.go:54` 客户端 `returnBind.BatchSize()` 返回 1；UDP 和 XHTTP6 都使用这个 bind。

- 如果 1.6 的“一次交付最多 32 包”直接放在 `returnBind` 并按“有就绪包才取”的方式实现，**XHTTP6 也可能得到一份收益**：减少每包一次 `ReceiveFunc`/队列唤醒/调度开销。
- 但这份收益是 CPU/系统调用层面的，不是丢包恢复；它不会改变 1.6 表中“FEC/ARQ 请求/剩余丢包”的结果。
- 需要确认 1.6 实际实现是否按 `udp != nil` 分支限制。若是，XHTTP6 不受影响；若要惠及 XHTTP6，必须显式泛化并单独测试。

### 2. 短时重排

XHTTP6 当前 `internal/link/tcp.go:199-254`：

- 全部包默认等 75 ms 或等待缺口超过 2048 序号；
- 小于等于 192 字节的包立即放行；
- 跳过的序号未来仍可一次性补交（2048 内）。

1.6 的 UDP 短重排是 1–5 ms、32 包或跨度 64 即放行。`TCPReceiver` 的 `orderQueue` 是独立代码，**1.6 不会自动改它**。如果把 1–5 ms 直接套到 XHTTP6，六条 TCP 流的到达偏差可能超过 5 ms，导致大量提前放行、把乱序交给内层 WG/TCP，反而增加内层重传。要做应当单独设计：例如按六路 RTT 差、ACK 间隔或实测乱序分布自适应，而不是直接抄 1–5 ms。

### 3. P3-BBR

P3-BBR 是 1.6 的基线（`cmd/xtund/embedded.go:194` 的 mipstack BBR，以及 `deploy/p3-bbr/host.sh` 的 C 主机默认 BBR/fq）。它对 XHTTP6 的潜在影响是间接的：

- 内层 WG 里的 TCP 连接会受益于内层 TCP BBR；
- C 的 `host.sh` 改默认 TCP 拥塞控制/队列，可能影响 XHTTP6 的外层 TCP 流；
- 但这不是 1.6 的 UDP 优化，也不是 1.6 表里 FEC/ARQ 的结果。若上线 1.6，应确保 P3-BBR 的 host 配置与 XHTTP6 环境一起考虑，不要把 P3-BBR 的收益归因到 1.6 FEC。

## 建议的验证与下一步

1. **把 1.6 的改动留在 UDP 分支**：在 `transport`/`mode` 进入 `serveTCP` 后不要读取 FEC/ARQ 配置；在客户端 UDP 的 `returnBind` 与 XHTTP6 的 `returnBind` 之间明确区分。否则可能把 1.6 的短重排/批量策略误用到 XHTTP6。
2. **单独做 XHTTP6 回归**：在 `labs/window-audit` / `labs/tcp-flow` 的六路测试上比较 1.6 前后，确认 1.6 没有改变 XHTTP6 的 `orderQueue`、跨路补发阈值和 ACK 行为。
3. **要提升 XHTTP6，先测这些点**：`orderQueue` 75 ms 等待、每路 pending 上限 128、55 ms 跨路补发阈值、两条路领先 8 ms 的条件、LaneAck 5 ms 间隔、每路 window、XHTTP 连接池/HTTP/2 设置。它们才是 XHTTP6 的直接变量。
4. **只考虑把“批量交付”做成 transport 无关**：这是 1.6 与 XHTTP6 唯一低风险共享点；测 CPU、系统调用、P95 和 100 ms 到达率，确认没有增加聚合延迟。
5. **如果以后要研究 XHTTP6 的短重排**：先抓六路到达时间差，按 RTT/ACK 反馈调阈值；不要把 UDP 的 1–5 ms/32/64 直接复制过去。XHTTP6 的 TCP 流内可靠，额外 FEC 不是正确方向。
6. **1.6 的验证补充**：1.6 README 的 `download.csv` 使用 Xray XHTTP 上行 + 内置 WG + UDP IPv6 回环，没有 XHTTP6 回程；要得出 1.6 对 XHTTP6 的结论，必须另做六路 XHTTP 的完整性/性能实验。
