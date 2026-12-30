# xTUN XHTTP6 / TCP 研究成果

日期：2026-12-31
分支：`research/xhttp6-bbr-fq`，基于公开 `research/tsubasa-split @ e9a6469`
最新提交：`ec76921`（功能改动提交为 `7dc3197`）

本包只包含 XHTTP6/TCP 回程研究内容，不包含 1.6 UDP FEC/ARQ 原始数据、密钥、订阅、SSH 凭据或手机抓包。

## 目录

- `notes/`：分析报告
  - `XHTTP6-VPS-AUDIT.md`：窗口审计、B 延迟方向
  - `XHTTP6-MATRIX.md`：窗口/队列/BBR 组合矩阵
  - `XHTTP6-LAYERS.md`：分层统计（裸 XHTTP、WG-only、xTUN、embedded）
  - `XHTTP6-BBR-FQ.md`：host BBR+fq 对照
  - `XHTTP6-IMPAIR.md`：丢包、CPU、IPv6、MTU 异常环境模拟
  - `XHTTP6-DETECTION.md`：抗检测/抗封锁评估及与普通 VLESS+REALITY+XHTTP 对比
  - `XHTTP6-IMPACT.md`：1.6 UDP 优化对 XHTTP6 的影响
  - `MAPPING.md`：1.6 优化映射（含 XHTTP6 结论）
- `code/tcp-xhttp6.patch`：相对 e9a6469 的 TCP 相关代码改动（`cmd/xtund`、`core`、`internal`）
- `code/commits.txt`：分支提交记录
- `harness/`：最终测试脚本和 Go overlay 文件
- `raw/`：VPS 原始结果文本与 CSV

## 主要结果

### 最终吞吐（VPS 2 vCPU，B 去程 75 ms / 回程 20 ms / 200 Mbps，A 20 ms，5 条下载流）

| 配置 | 吞吐 |
|---|---:|
| XHTTP6 + 外部 Xray WG，512/200 | 83–84 Mbps |
| XHTTP6 + embedded WG + BBR，默认 128/55 | 151.6–152.2 Mbps |
| XHTTP6 + embedded WG + BBR，512/200，A10 | 163.3–166.9 Mbps |
| XHTTP6 + embedded WG + BBR，512/200，A20 | 182.4–184.6 Mbps |
| 裸 XHTTP 6 条并发（对照） | 197.1 Mbps |
| P3 embedded WG + BBR，单条内层 TCP | 148.9 Mbps |
| P3 embedded WG + CUBIC，单条内层 TCP | 131.4 Mbps |

### 丢包敏感性（embedded WG + BBR，512/200，A20）

| 注入 | 丢包 | 吞吐 |
|---|---:|---:|
| B down（C→手机数据） | 1% | 161.6 Mbps |
| B down | 2% | 120.4 Mbps |
| B down | 5% | 55.0 Mbps |
| B down | 10% | 12.3 Mbps |
| B down | 20% | 6.6 Mbps |
| B up（手机→C 请求） | 1% | 180.6 Mbps |
| B up | 2% | 184.4 Mbps |

### CPU 配额（client + xray + server 合计）

| 配额 | 吞吐 |
|---:|---:|
| 不限（实测约 1.62 核） | 184.7 Mbps |
| 1 核 | 118.4 Mbps |
| 0.5 核 | 34.7 Mbps |
| 0.25 核 | 12.6 Mbps |

## 代码改动摘要

- `cmd/xtund/tcp.go`：`serveTCP` 使用 `openBackend()`，支持 `-embedded-config` 时走内置 WG，否则回退外部 Xray WG；新增 `-tcp-pending`、`-tcp-age`。
- `cmd/xtund/main.go`：解析上述参数。
- `cmd/xtund/embedded.go`：`embeddedSlots` 从 4 提升到 16。
- 所有改动均通过 `XHTTP6_6` 测试，外部 Xray WG 路径仍可回退。

## 复现提示

- 正式构建服务端：`go build ./cmd/xtund`
- 测试时使用 `-embedded-config` 和 `-tcp-pending 512 -tcp-age 200`。
- VPS 实验使用临时 loopback 地址、本地 REALITY target 和 Go overlay 测试 harness；真实公网、Android 真机和 1.6 二进制尚未验证。
- 原始 harness 依赖 `labs/window-audit` 和本地 Go/Xray；`harness/` 中保存的是最终 overlay 文件和 `impair-runtest.sh`。
