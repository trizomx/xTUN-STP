# TCP 回程手机实测与构建索引

手机端反馈 TCP 下行达到约 **100 Mbps**。目前缺少该轮的节点、上行协议、持续时间和满载延迟，暂不归因于 SSH、SS、窗口设置或单项算法。此前估计约 15 秒的 Speedtest 属于 C+B 约 90 Mbps 那一轮。[脱敏记录](mobile.csv)

| 阶段 | 变化 | 对应源码 |
|---|---|---|
| T1 | 六路 XHTTP 复用内置 WG 和内层 BBR，每路窗口 512 帧，暂停派发阈值 200 ms，内置会话仍为 4 | [fe6b171](https://github.com/trizomx/xTUN-STP/commit/fe6b171) · [安装与回滚](../../deploy/t1/README.md) |
| T1-SS | 增加普通 Shadowsocks TCP 入口，仅允许交给 xtund，保持原 XHTTP 入站 | [1d2cff5](https://github.com/trizomx/xTUN-STP/commit/1d2cff5) · [安装与回滚](../../deploy/t1ss/README.md) |
| T2 | Android 通过 return-proxy 独立指定六路回程，支持 SS 或 SSH 串联 SS 上行，兼容旧订阅 | [8ffe5d7](https://github.com/trizomx/xTUN-STP/commit/8ffe5d7) · [配置](../../docs/yaml.md) · [复现](../t2/README.md) |

[测试包与校验值](https://github.com/trizomx/xTUN-STP/tree/research/test-builds/tcp) 按原始交付归档。客户端包版本为 1.6.1-T2，服务端及客户端保留构建所需的共用诊断代码。单独的 UDP 诊断版未发布。服务端 T1-SS 需先安装 T1。安装操作涉及重启，先阅读各版本说明。

## 观测边界

- 原 A+B 约 30 Mbps。T1 A+B 起初约 60–70 Mbps，随后约 35 Mbps。T1 C+B 不同轮次曾测得约 35、70、90 Mbps。线路、时间和上行条件同时变化，未做配对控制。
- 本地回环使用测试地址映射，SS 直连、SSH 串联 SS、旧 XHTTP 六路各自通过 IPv4 和 IPv6 测试，每轮五条业务连接各校验 2 MiB。UDP 对照通过。构建签名与 1.6.0 一致。手机数据由用户反馈，未收集订阅、密钥、原始日志或抓包。
- 下一次在同一设备、网络、测速目标上交错测试各组合。每轮空闲 15 秒、下载 60 秒、恢复 15 秒，记录持续吞吐、上行占用、负载 P95、重传与六路在线数。保留真实外层 ACK RTT 的独立验证。
