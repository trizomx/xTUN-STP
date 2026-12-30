# 1.6 优化点与代码落点

## 来源与基线

| 项 | 内容 |
|---|---|
| 1.6 说明 | `notes/v1.6/README-1.6.md`（用户提供） |
| 代码基线 | `research/tsubasa-split`，提交 `e9a6469` |
| 前身 | `deploy/p3-bbr/`、`labs/p3-bbr/`、`docs/roadmap.md` 的 P3-BBR |
| 公开仓库中的 1.6 源码 | 未找到；只有 README |
| 基线测试 | 1.6 README 称用历史提交 `e9a6469` 与“当前版本 internal/link”对照 |

P3-BBR 的作用点：`cmd/xtund/embedded.go:194`（mipstack 的 `CongestionControlBBR`）、`cmd/xtund/main.go:242`（启动日志）、`deploy/p3-bbr/host.sh`（主机默认 BBR/fq）。它是 1.6 的基线，不是 1.6 新增的 UDP 优化。

## 逐项映射

| 1.6 优化 | 1.5 基线代码位置 | 作用路径 | XHTTP6 是否经过 |
|---|---|---|---|
| 自动模式两秒反馈；丢包上升立即跟随，下降按 0.65 旧值 + 0.35 新值平滑 | `internal/link/fec.go:196-203`（`Sample`），`internal/link/fec.go:205-231`（`Adapt`）；`core/adapter/bind.go:176-187`（每 2 秒反馈）；`cmd/xtund/main.go:123-141,197-205`（反馈通道） | UDP 回程 FEC | **否** |
| 丢包达到 7.5% 时目标 10+3；受订阅 `max-overhead` 限制 | `internal/link/fec.go:32-40`（Options），`internal/link/fec.go:160-193`（Flush/credit） | UDP 回程 FEC | **否** |
| 去掉 RTT 单次变化触发校验比例骤降 | `internal/link/fec.go:210-222`（原 `s.Jitter > 60` 条件） | UDP 回程 FEC | **否** |
| 接收端从校验包读取实际分组大小 | `internal/link/receiver.go:73-226`（`Accept`，尤其 167-171 的 group 元数据） | UDP 回程 FEC | **否** |
| 已有校验覆盖的缺口先等一轮；重传原始片与缓存分片一起解码；首轮失败再逐包请求 | `internal/link/receiver.go:144-225`（组解），`internal/link/arq.go:155-184`（请求），`internal/link/arq.go:65-89`（重发） | UDP 回程 FEC/ARQ | **否** |
| 不新增校验片帧；沿用认证帧和重传上限 | `internal/link/fec.go:114-124`（XT4D），`internal/link/arq.go:65-89`（上限/缓存） | UDP 回程 FEC/ARQ | **否** |
| 客户端 ARQ 启用时 1–5 ms 短重排，32 包或跨度 64 放行，迟到补包立即交付 | 当前 UDP 路径无此重排；`core/adapter/bind.go:114-139` 收到即入队。XHTTP6 另有 `internal/link/tcp.go:199-254` 的 `orderQueue`（75 ms/2048） | UDP 回程 ARQ（按 README 描述） | **否**；XHTTP6 用自己的 75 ms 重排 |
| UDP 模式向 WG 一次交付最多 32 包，仅取已就绪数据 | `core/adapter/bind.go:54` 当前 `BatchSize()=1`；`core/adapter/bind.go:55-86` 当前每次取一包 | 客户端 UDP 模式 | 共享 `returnBind` 代码，但 1.6 描述限定 UDP；若泛化才可能惠及 XHTTP6 |
| 混合恢复（由重传触发的额外解码）计入 FEC 统计 | `internal/link/receiver.go:27,34-47,48-67`（Sample/Report）；`core/adapter/bind.go:181-187`（上报） | UDP 统计 | **否** |
| 默认保留 P3 BBR | `cmd/xtund/embedded.go:194`，`cmd/xtund/main.go:242`，`deploy/p3-bbr/*` | 内层 WG TCP/主机的 BBR/fq 配置 | 不属于 1.6 FEC/ARQ 改动；只能通过内层 TCP/主机设置间接影响 |

## 结论

1. 1.6 的 FEC/ARQ 优化全部位于 UDP 分支（`link.NewEncoder`/`link.NewARQReceiver`），XHTTP6 走 `TCPReceiver`（`internal/link/tcp.go`）和 `cmd/xtund/tcp.go`，不经过这些代码。
2. XHTTP6 的客户端连接分支在 `core/adapter/transport.go:177-180` 只发送 `transport: xhttp6-v2`；服务端在 `cmd/xtund/main.go:75-82` 进入 `serveTCP`，不解析 FEC/ARQ 参数。因此 1.6 的自动 FEC、10+3、混合解码、短重排对 XHTTP6 **没有直接作用**。
3. 唯一可能共享的是 `returnBind` 的批量交付（当前 `BatchSize()=1`）。1.6 描述为“UDP 模式”，如果实现时按 transport 分支，XHTTP6 不受影响；如果把它做成 `returnBind` 通用能力，XHTTP6 也可能收益，但这是 CPU/系统调用优化，不是可靠性优化。
4. 1.6 的“1–5 ms 短重排”只明确用于 UDP ARQ；XHTTP6 已有自己的 75 ms/2048 重排（`internal/link/tcp.go:199-254`），两者不能直接混用。
