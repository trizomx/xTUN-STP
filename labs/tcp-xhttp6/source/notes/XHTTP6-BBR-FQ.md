# XHTTP6 手动 BBR/fq 验证

分支：`research/xhttp6-bbr-fq`（从 `research/tsubasa-split @ e9a6469` 创建）。

## 环境

- VPS：Debian x86_64，2 vCPU；实验使用 `labs/window-audit` 的当前 XHTTP6 代码，未使用 1.6 源码。
- 测试参数：B 去程（手机→服务器）75 ms、B 回程 20 ms、A 双向 20 ms、A 上行 10 Mbps、B 上限 200 Mbps、5 条下载流。
- VPS 进入测试前已经有 `net.ipv4.tcp_congestion_control=bbr`、`net.core.default_qdisc=fq`、默认 IPv4 出口 `root fq`；没有执行 `host.sh`。为验证效果，临时切到 CUBIC/fq_codel 测对照，结束后已恢复 BBR/fq。
- 注意：`labs/window-audit` 的客户端、Xray、B 转发器和服务端都在同一台 VPS 上；host 默认 BBR/fq 会同时影响所有本机 TCP，不能把本次差异全部归因于 C 侧。

## 结果

| 配置 | pending/age | 下载 Mbps |
|---|---|---:|
| BBR + fq | 128/55 | 85.92 |
| BBR + fq | 512/200 | 80.16 |
| CUBIC + fq_codel | 128/55 | 78.80 |
| CUBIC + fq_codel | 512/200 | 74.18 |

同条件单轮差异约 8–9%，但测试是 host-wide 切换、单轮且波动明显；不能据此认为 C 侧 BBR+fq 对六路有稳定收益。远端实验已清理，VPS 已恢复 BBR/fq；原始 CSV 在 `.lab/results/window-audit-vps-bbrfq-results.csv`。
