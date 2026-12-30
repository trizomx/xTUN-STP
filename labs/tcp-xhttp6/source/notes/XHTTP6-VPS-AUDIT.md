# XHTTP6 VPS 窗口审计记录

## 环境

- 当前公开 `research/tsubasa-split @ e9a6469` 的 `cmd/xtund/tcp.go`、`internal/link/tcp.go` 和 `core/adapter` XHTTP6 实现，没有使用 1.6 源码或 1.6 APK。
- 使用 `labs/window-audit` 的 Go overlay（`probe.py`）构建 `server` 和 `client`，在 VPS 上运行；VPS Debian x86_64、2 vCPU、约 948 MiB 内存。
- VPS 临时 zram 512 MiB 保留设备，实验期间按需开启 swap；实验后关闭。
- 实验进程已停止，远端临时目录已清理；原始日志与 CSV 均在本地 `.lab/results/`。

## 两种 B 延迟方向

`labs/window-audit` 原始代码把 150 ms 放在 client→server 方向，server→client 数据为 20 ms；这与用户描述的“C 去程 150 ms、回程 20 ms”可能不是同一方向。因此做了两套：

1. **原方向**：client→server 150 ms，server→client 20 ms。
2. **交换方向**：client→server 20 ms，server→client（C→手机数据）150 ms。用户后来澄清“去程”指手机→服务器方向，因此这一组只是反向对照，不是主场景。

两组均固定：

- A：双向 20 ms，A 上行上限 10 Mbps（另做了 7/20/50 对照）。
- B：带宽上限 200 Mbps。
- 5 条下载流 + 一条回显流。
- 当前 XHTTP6 生产代码：每路 pending 上限 128，out 160，55 ms age 门限。

## 原方向结果（client→server 150 ms）

| A 上限 | pending | age | 下载 Mbps | 备注 |
|---:|---:|---:|---:|---|
| 7 | 128 | 55 | 64.53 | 单轮 |
| 10 | 128 | 55 | 83.94 / 72.73 | 两轮 |
| 10 | 256 | 55 | 79.11 | 单轮 |
| 10 | 512 | 55 | 77.96 | 单轮 |
| 10 | 512 | 200 | 82.84 | 单轮 |
| 20 | 128 | 55 | 76.59 | 单轮 |
| 50 | 128 | 55 | 77.11 | 单轮 |
| 10 | 512 | 200 | 61.74 | 1 条下载流 |

在该方向下，增大 pending/age 没有明显改善，A 超过 10 Mbps 也没有明显改善；当前瓶颈不在“128 帧/55 ms”这一组参数（至少该实验的 5 流场景下）。`window-audit` 结果和 CPU/调度都有波动，单轮差异不能过度解读。

## 交换方向结果（server→client 150 ms）

| A 上限 | pending | age | 下载 Mbps | 说明 |
|---:|---:|---:|---:|---|
| 10 | 128 | 55 | 25.19 | 基线 |
| 10 | 256 | 55 | 27.22 | |
| 10 | 512 | 55 | 14.51 | 单轮波动/显著变差 |
| 10 | 512 | 200 | 44.82 | 比基线高约 78% |
| 10 | 512 | 200 | 7.51 | 1 条下载流 |
| 20 | 512 | 200 | 25.74 | 单轮 |
| 50 | 512 | 200 | 43.26 | 单轮 |

在“C→手机数据 150 ms”方向下，基线约 25 Mbps，与用户手机约 30–40 Mbps 同一量级；把 pending 512 且 age 放宽到 200 ms 后达到约 45 Mbps。单改 pending 或只改 age 都不稳定。

## 结论

1. 当前 XHTTP6 在长数据路径延迟下，**55 ms 停止分配门限会明显压住吞吐**；单纯增大 pending 不够，age 必须与 RTT 绑定或按相对慢路判断。
2. 即使 pending 512/age 200，仍只到约 45 Mbps，离 150 Mbps 很远；还要继续查六路外层 TCP/CPU、A 上行、客户端接收窗口和 B 路径。
3. 原方向的 80 Mbps 说明 XHTTP6 的 128/55 参数并非所有延迟方向的瓶颈；必须先明确真实 B 路径的 150 ms 到底是哪一方向。
4. 以上为 VPS 上两核、用户态转发器、5 条内层 TCP 的 lab 结果，不代表 Android 手机或真实公网。

## 原始文件

- `.lab/results/window-audit-vps-211925.txt`（原方向）
- `.lab/results/window-audit-a7-vs-a10-212055.txt`
- `.lab/results/window-audit-vps-swapdelays-212330.txt`（交换方向）
- `.lab/results/window-audit-vps-swapdelays-a20a50-212456.txt`
- `.lab/results/window-audit-vps-swapdelays-results.csv`

## 追加：B 去程 75 ms（手机→服务器方向）

用同一 XHTTP6 当前代码、五条下载流、A 上行 10 Mbps、B 200 Mbps，把 B 的 client→server 延迟从 150 ms 改为 75 ms：

| A 上限 | pending | age | 下载 Mbps |
|---:|---:|---:|---:|
| 10 | 128 | 55 | 78.76 |
| 10 | 256 | 55 | 86.73 |
| 10 | 512 | 55 | 78.22 |
| 10 | 512 | 200 | 95.42 |
| 10 | 512 | 200 | 66.29（单条下载流） |
| 20 | 512 | 200 | 77.14 |
| 50 | 512 | 200 | 70.02 |

75 ms 相比 150 ms 没有出现数量级提升；放宽窗口/年龄到 512/200 的最好一轮约 95 Mbps，仍远低于 150 Mbps。提高 A 上限到 20/50 Mbps 也没有改善，且单轮波动较大。这说明当前约 80–95 Mbps 的瓶颈不只是 B 去程延迟或 128/55 窗口，还要查六路外层 TCP、内层 TCP、CPU 和 B/C 的实际吞吐。

## 追加：实际手机 RTT 45 ms（2026-12-30）

用户澄清：中国移动网络下，手机→服务器的去程不绕路，实际 RTT 约 45 ms、单程约 22 ms，不是 150 ms；150 ms 是压力模拟参数。此时 40 Mbps 的瓶颈不能再用 150 ms 下的 BDP/窗口解释：

- 45 ms 下 150 Mbps 需要约 0.84 MB 在途，40 Mbps 只需约 0.225 MB；1 MiB 接收窗口在 45 ms 下可支撑约 180 Mbps，因此不是 1 MiB 窗口上限。
- 仍需确认 mipstack TCP 的发送缓冲是否停在初始 256 KiB：256 KiB / 45 ms ≈ 45 Mbps，数值上接近当前约 40 Mbps；需检查 `SendBufferCapacity`/`ReceiveBufferCapacity` 并测试 2–4 MiB 发送/接收缓冲。
- 其它候选：A 10 Mbps 的 ACK/控制容量（40 Mbps 时一般不是主要限制，150 Mbps 时需要复测）、服务器/手机 CPU、B 路径实际吞吐、单条 TCP 窗口或拥塞控制。
