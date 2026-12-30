# xTUN 分离传输研究

[六路 XHTTP TCP 预研与验收计划](tcp-xhttp6/README.md)

[历史实验索引](history/README.md) · [窗口和缓冲](window-audit/README.md) · [Tsubasa 独立分支](https://github.com/trizomx/xTUN-STP/tree/research/tsubasa-split/labs/tsubasa)

## UDP 研究进度

| 阶段 | 数据与范围 |
|---|---|
| [Tsubasa](tsubasa/README.md) | [高丢包数据](tsubasa/high-loss.csv)，覆盖 3%、5%、10%、15% |
| [WG 批量接收](wg-batch/README.md) | 隔离用户态栈和收包批量 |
| [完整 UDP 链路](full-udp/README.md) | [接收缓冲](full-udp/buffers/README.md) 和 [批量对照](full-udp/batch/README.md) |
| [P3 单目标原型](embedded-wg/README.md) | 8 轮内外置 WG 回环对照，保留异常值 |
| [P3 手机测试版](../deploy/p3/README.md) | 内层 IPv4 TCP 和 UDP，外层双栈。已记录首轮公网反馈 |
| [P3 BBR + fq](p3-bbr/README.md) | 移动网络持续吞吐约 30 Mbps，待重复对照 |

## 1.5 多路 TCP 回程

**当前基线为六路共享回程连接池。** 先用 fair6 做独立帧对照，再用 tcp-inner 验证真实内层 TCP。正式发布版 1.4 仍用 UDP 回程。这里的程序只用于本地研究，不能当作服务器安装包或手机订阅。

目标是在 IPv6 反向 ACK 较慢时，尽量保持低延迟下行。原型将内层数据和应用反馈通过 IPv4 上行，标准 TCP 的 ACK 仍走各自的连接。多个业务流共享连接池。若手机有五条下载流，单会话六路配置下手机至 B 共六条回程 TCP，XHTTP 上行另计。

| 阶段 | 可复现内容 | 证据范围 |
|---|---|---|
| [固定 TCP 回程](tcp-return/) | XHTTP、TLS、WireGuard、HTTP 下载及 UDP 回显 | 本机回环，模拟 A 和 B |
| [双路调度](tcp-scheduling/) | 轮发、主备、补发与乱序 | 应用层暂停交付 |
| [慢 ACK](tcp-ack/REPORT.md) | 正反向分别引入 20 和 150 ms 延迟 | 内存 gVisor TCP，理想应用反馈 |
| [限额调度](tcp-flow/REPORT.md) | 发送额度、队列等待、补发开销、防重放窗口 | 独立帧，未运行完整内层业务 |
| [二至五路对照](tcp-flow/FIVE.md) | 同一算法改变连接池大小 | 15 轮本地对照，保留异常值 |
| [第一阶段内层 TCP](tcp-inner/REPORT.md) | 接收重排、满载小请求、动态超时及多路断线重建 | 四个 gVisor 协议栈，未接公网 |
| [六路加密对照](tcp-inner/CHAIN.md) | 慢路补发、WireGuard 与本地 XHTTP、累计反馈 | 回程使用 gVisor，未接生产服务 |
| [会话绑定与持续负载](tcp-inner/AUTH.md) | 双向 TLS、断线和静默故障、存活堆 | 本机回环与内存协议栈 |
| [Alpha2 窗口审计](window-audit/README.md) | 18 轮窗口、慢路门限和回环接收缓冲测试 | Linux 应用层延迟模拟，未覆盖 Android 和公网拥塞 |

## 结论与边界

在 [六路测试](tcp-flow/README.md) 的 180 Mbps 负载、单路定期丢包条件下，三轮有效吞吐中位数为 179.48 Mbps，单向交付 P95 中位数为 115.99 ms。五路对照出现了秒级排队。测量窗口较短，尚未确认长期稳定性。各阶段测试边界不同，完整回环验证和高负载模拟不能合并解读为 Android 公网测速。

第一阶段已加入内层 TCP 反压和有序交付测试。定期丢包仍显著影响吞吐，完整链路和真机待验证。未发布 1.5 APK、xtund 或订阅变更。

窗口审计复用主仓库和固定版本的 Mihomo，其余独立模块按各自说明运行。依赖和运行步骤见各目录 README。串行运行以避免端口竞争及负载干扰。只保留临时生成身份的代码和本地合成测试数据。
