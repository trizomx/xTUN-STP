# P3 内层 BBR 手机公网观察

Android 1.5.0-alpha2，移动网络，A+B IPv6 UDP。两次截图均为规则模式、自动 FEC。吞吐来自使用者的近似读数，其他指标取自各自连接的状态页。[数据表](mobile.csv) 用相同上下界表示单个近似读数。

| 观察项 | 原 P3 | P3 BBR + fq 升级后 |
|---|---:|---:|
| 峰值 Mbps | 40 | 50 |
| 持续 Mbps | 20–25 | 约 30 |
| 原始丢包 → 剩余丢包 | 1.32% → 0.66% | 9.43% → 6.03% |
| FEC 恢复包数 / 接收冗余 | 7 / 6.10% | 19 / 9.65% |
| ARQ 补回包数 / 请求次数 | 591 / 1978 | 1896 / 9685 |
| 乱序包数 | 2781 | 16 |

升级后观察到的持续吞吐高出约 5–10 Mbps，剩余丢包也更高。保留 BBR 作为后续实验基线。每种配置仅一次现场反馈，缺少相同测速目标、时段、总包数、流量命中规则及 C 的实际队列状态记录，无法单独归因于 BBR 或 fq。累计包数不宜直接比较，截图 RTT 是单次采样，使用者反馈延迟正常波动。

## 验证范围

- [内层改动](https://github.com/trizomx/xTUN-STP/commit/0bd2fd0) 只调整内置 WG 的 TCP 控制器。IPv4、IPv6 外层本地回环均检查实际连接 cc=bbr，TCP 和 UDP 回显通过。10 项 Go 测试通过。
- 主机配置与回滚使用模拟 systemctl、tc 和 sysctl 测试，含失败恢复及保护已有自定义队列。手机现场没有独立核验 Linux 参数。
- [原始升级包与校验值](https://github.com/trizomx/xTUN-STP/tree/research/test-builds/p3-bbr) · [部署与回滚](../../deploy/p3-bbr/README.md)。包由提交前的工作树构建，保留原始文件。
- [Tsubasa 历史实验](../tsubasa/README.md) 使用模拟数据报，尚未完成同一 BBR 配置下的完整 TCP 链路对照。
