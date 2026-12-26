# 分离传输实验数据索引

这里补录 17 份历史 CSV，共 1,085 条数据行，包含逐包采样和汇总行。仅限本机实验和仿真。本次没有重跑历史测试。保留首轮、异常值和复测记录，统一为 UTF-8、LF。文件中的时间戳仅供同一轮对齐。吞吐单位为 Mbps，延迟单位为 ms，未单列的环境条件不可从结果反推。

## 早期回环与网络模拟

| 数据 | 读法 |
|---|---|
| [上下行分离与 IPv6 直连](early/latency.csv) · [240 个样本](early/latency-samples.csv) | 三轮配对。hybrid 热连接中位数 41.93–42.70，v6 直连 171.49–171.79。冷启动另列 |
| [协议](early/comparison.csv) · [链式代理](early/chain.csv) | 比较 Vision、SS2022、SSH、XHTTP。链式代理另列第二段的附加 RTT |
| [稳态](early/steady.csv) | 751 个采样点，首个包含冷启动。handshake 为握手时间戳，比较相邻值可找到重新握手的位置 |
| [交付](early/delivery.csv) · [网络变化](early/network.csv) · [队列](early/fifo.csv) | IPv4/IPv6、双层 NAT、防火墙、绑定过期、换 IP 和端口、限速。仅提取观测指标，去除端点和日志 |
| [固定 TCP 回程](early/fixed-tcp.csv) | 三轮，每轮校验 3 次 1 MiB HTTP 下载和 100 次 1200 字节 UDP 回显 |

## 传输与排队

- [Alpha2 六路](transport/xTUN-alpha2-local.csv) 记录 12 轮不同延迟和业务线程的测量。[分路快测](transport/xtun-lanes-quick.csv) 固定五条业务流、上行 7 Mbps，分别测 1、2、4、6 路，每档只有一次，无法据此确定最优路数。
- [流控模型](udp/flow.csv) 记录 Brutal 发送器补偿开关和容量上限，属于离线模型。[模拟业务包](udp/udp.csv) 使用 1300 字节有效载荷，按 150 Mbps 提交，去掉首秒后统计 8 秒吞吐。missing 使用整轮唯一收包数。零注入时也有缺失，不应将两行差值解释为丢包带来增益。[历史代码片段](source/) 依赖当时的内核扩展和测试环境，按文本保存，无法单独编译。
- [发送速率](udp/xtund-wg-pacing.csv) 的 pace 为限速设置，0 表示不启用。[100 Mbps 交接](udp/xtund-handoff.csv) 与 [200 Mbps 交接](udp/xtund-wg-pacing-200.csv) 比较同步与异步发送。wg_socket_drops 为采样期间增量，wg_drops_all 含预热。NA 表示缺测，负的 post_observed_ms 表示最后采样早于测量结束。
- [双端接收缓冲](udp/xtun-udp-other.csv) 固定五条业务流，回程上限 200 Mbps。base2 与编译重叠，排除出对照。serverbuf、clientbuf 和 both 分别在服务端、客户端和两端申请 512 KiB 接收缓冲。both 和 both2 下载 84.67、86.76，负载 P95 升至 157.86、104.10。both_up20 把上行上限从 7 提到 20。内核丢包计数按套接字列出。

## 独立研究分支

[Tsubasa 适配、固定依赖和复现方法](https://github.com/trizomx/xTUN-STP/tree/research/tsubasa-split/labs/tsubasa) · [对照 CSV](https://github.com/trizomx/xTUN-STP/blob/research/tsubasa-split/labs/tsubasa/results.csv)

1% 回程丢包下，xTUN 和 Tsubasa 分别交付 149.17 和 149.14 Mbps，均收齐 75,000 包。此处业务负载限定为 150 Mbps，采用模拟上行和本地 UDP，未运行真实 WG 和 XHTTP。请勿直接与上面的完整链路吞吐比较。
