# XHTTP6 回程外层抗检测/抗封锁评估

基于当前公开分支 `research/tsubasa-split @ e9a6469` 及本地分支 `research/xhttp6-bbr-fq`（提交 `7dc3197`），未使用 1.6 源码或 APK。

## 结论（先说结果）

1. **回程外层仍然是 VLESS + REALITY + XHTTP。** 六条独立 VLESS/XHTTP 客户端（`core/adapter/xhttp_return.go:73-100` 的 six-slot pool），每条都带 `tls=true`、REALITY、`client-fingerprint`、XHTTP `mode=auto`；没有旧版 TCP 外层，也没有再嵌套一层旧回程 TLS。alpha2 文档与此一致（`docs/v1.5-alpha2.md:91`）。
2. **按“协议形态/被动 DPI/REALITY 主动探测”这个要求，基本满足。** 外层是标准 VLESS/REALITY/XHTTP/TLS1.3；未认证连接由 REALITY 转给目标站，B 的 Realm 只是 TCP 转发，主动探测最终落到 C 的 Xray REALITY 入站。
3. **按“高抗封锁弹性、长期稳定不被识别”的要求，不够。** 最大问题是固定 SNI 硬编码、单点入口与无自动降级/轮换、回程未复用上行 XHTTP 的伪装选项，以及真实公网/DPI 环境未验证。

## 当前外层结构

| 部分 | 协议与位置 | 说明 |
|---|---|---|
| 上行控制/数据 | 手机 → A（Realm/TCP 转发）→ C 的 VLESS+REALITY+XHTTP 入站；到 xtund 的控制流在 VLESS 内部再走一条 pin 的 TLS1.3 | `core/adapter/transport.go:147-171`、`core/adapter/pin.go:26-56` |
| 六路回程 | 六条独立 VLESS+REALITY+XHTTP 客户端，手机 → B（Realm TCP 转发）→ C 的同一 XHTTP 入站 | `core/adapter/xhttp_return.go:73-100` |
| 六路目标 | 每条 VLESS 目标为 C 的 `127.0.0.2:port`，只监听回环，由 Xray 直连规则转发给 xtund | `docs/v1.5-alpha2.md:40-60` |
| 内层 | WireGuard（P3 路径可在服务端换 embedded WG + mipstack BBR） | 内层密文，外层不可见 |
| 回程验证 | 每条 lane 用 REALITY 外层，再用上行 TLS exporter、随机挑战、槽位/代次绑定 | `internal/link/tcp.go`、`cmd/xtund/tcp.go` |

## 逐项评估

| 威胁 | 现状 | 判断 |
|---|---|---|
| 被动 DPI 识别协议 | 外层只有 VLESS/REALITY/XHTTP/TLS1.3，没有明文 xTUN 头 | 较强 |
| 主动探测 C 的端口 | REALITY 对未认证连接回落到 `dest`；Realm 只转发 TCP | 较强 |
| 主动探测 B 的 relay 端口 | Realm 转发到 C 的 XHTTP 入站，行为同上 | 较强 |
| SNI 被封锁/域名失效 | SNI 硬编码为一个常量 `aws-br-cdn.kwai.net`，且强制上行 `servername` 等于它（`xhttp_return.go:14,48`）；代码无 SNI 轮换/回退 | **不满足弹性要求** |
| C 的 IP 或 XHTTP 入站被封锁 | 六路和上行都依赖同一个 C 的 REALITY+XHTTP 入站、同一组 UUID/short-id/path/SNI | **单点**；只能手工换节点，现有连接会断 |
| B/A 入口 IP 或端口被封锁 | 入口 IP 来自 WG 节点 server，端口来自 relay-port；无自动多入口切换 | 中等偏弱 |
| 流量分析（连接数/时序/大小） | 同一客户端对同一 SNI/端口保持 6 条长连；每约 5ms 发送 LaneAck、每 5s Ping；固定 1250 字节左右帧；没有 padding/随机化 | 中等；可被统计特征区分 |
| 与真实浏览器行为差异 | 若 XHTTP 协商 H2，浏览器通常对同一源用 1 条 H2 连接；当前是 6 条独立 XHTTP 客户端/连接 | 中等风险 |
| 上行/回程伪装一致性 | 回程只复制 path/host/mode/uuid/REALITY/fingerprint（`xhttp_return.go:51`），没有复制 xhttp-opts 中的 padding/session/method 等选项；`download-settings` 必须为空 | 中等风险，可能与上行形态不一致 |
| 自定义控制 TLS | 手机到 xtund 的控制连接是 pin 的自签 TLS1.3，但位于 VLESS 内部，公网不可见（`transport.go:161`） | 可接受；但不要在没有 VLESS/REALITY 外层时暴露 |
| 真实环境验证 | 本地测试用临时 REALITY + 本地 target，未覆盖真实 CDN target、真实 DPI、运营商 QoS/封锁；文档也说明集成测试不含 REALITY/Realm/最终 SS 节点 | **未验证** |

## 是否满足“要求”的判断

- 如果要求是：**回程外层仍是 XHTTP + REALITY + VLESS，去除旧 TCP 返回的嵌套 TLS，常规被动 DPI 与 REALITY 主动探测下可用** → 当前实现满足。
- 如果要求是：**能抵抗 SNI 封锁、IP/端口封锁、长时间流量识别，并具备自动切换/降级** → 当前实现不满足，主要缺口：
  1. 固定硬编码 SNI，无多 SNI/多 path/多入口轮换；
  2. 六路与上行共用 C 的同一 XHTTP 入站与认证参数，单点失效；
  3. 六条独立长连接 + 5ms/5s 控制节奏，缺少 padding/时序随机化；
  4. 回程没有复用上行的 XHTTP 伪装参数；
  5. 未在真实公网/DPI 环境验证。

## 建议加固顺序

1. **把 SNI 从硬编码常量改为配置项**：允许订阅提供 `return-sni`/`serverNames` 列表，在握手失败/主动封锁时轮换；至少不要强制节点 `servername` 必须等于常量。
2. **多入口/多协议回退**：同一会话支持 B/D/A 多入口或 IPv4/IPv6/UDP-XHTTP 的自动 fallback，并处理切网；当前 `fallback=false` 且不能自动切换。
3. **统一伪装参数**：回程 XHTTP 复制上行的 padding/host/method/session 等选项，避免六路与上行形态不同；确认 `xhttp-opts` 与 Xray 服务端一致。
4. **降低流量特征**：评估合并 lane 或浏览器式连接复用，减少六条同 SNI 长连接；对 LaneAck/Ping 做聚合/随机化，必要时加 padding。
5. **真实环境验收**：用真实 `dest` 做 REALITY 目标，做主动探测、SNI 替换、域名阻断、端口阻断、长时流量统计测试；记录六路连接数、TLS 指纹、包尺寸/时序分布。
6. 在完成上述之前，不建议把当前固定 SNI + 单点入口方案当成“长期抗封锁”方案；它更像是 alpha2 的协议原型。

## 附录：关键代码位置

- `core/adapter/xhttp_return.go:14`：固定 `returnSNI`。
- `core/adapter/xhttp_return.go:48,51`：强制 VLESS/REALITY/XHTTP、`servername == returnSNI`、`mode == auto`、无 `download-settings`，并构造六路 XHTTP 选项。
- `core/adapter/xhttp_return.go:73-100`：六条独立 VLESS 客户端池。
- `core/adapter/transport.go:161`：控制连接在 uplink 上再套 pin TLS1.3。
- `core/adapter/pin.go:26-56`：pin 的 TLS 验证。
- `docs/v1.5-alpha2.md:79-91`：固定 SNI、REALITY、六路说明。

## 与普通 VLESS + REALITY + XHTTP 的安全对比

### 先说结论

- **外层协议完全相同**：xTUN XHTTP6 的六路回程就是六条普通 VLESS + REALITY + XHTTP 客户端；它不是新协议，不会比同配置的普通 VLESS/REALITY/XHTTP 更抗被动 DPI 或 REALITY 主动探测。
- **抗检测/抗封锁**：普通单入口、按标准参数配置的 VLESS+REALITY+XHTTP 至少不弱；xTUN 额外引入六路长连、双入口（A 上行 + B 回程）、周期控制包、内嵌 TLS 控制握手等可被统计/时序分析的形态。
- **认证与隔离**：xTUN 多一层对内层控制/数据的认证（inner TLS pin、WireGuard、LaneProof 与上行 TLS exporter 绑定、admission token），比裸 VLESS 多一层"防未授权使用 xtund / 防 VLESS 节点被共享时不被窥探"，但服务器端仍是同一台 C，最终信任边界没有变成端到端。
- 因此：**如果目标是"更安全地抗检测/抗封锁"，xTUN 不优于普通 VLESS+REALITY+XHTTP，主要价值是性能与双路径结构；如果目标是"内层认证、隔离和控制"，xTUN 略强。**

### 相同部分

| 维度 | xTUN XHTTP6 | 普通 VLESS+REALITY+XHTTP |
|---|---|---|
| 外层握手 | REALITY TLS1.3，target 回落 | 同 |
| 传输 | XHTTP，`mode=auto`，客户端指纹 | 同 |
| 认证 | VLESS UUID + REALITY short-id/public key | 同 |
| 主动探测 | 未认证连接由 REALITY 转发到 dest | 同 |
| 被动 DPI | 只见 REALITY/XHTTP/TLS | 同 |

### 差异与风险

| 维度 | xTUN XHTTP6 额外情况 | 相对普通方案 |
|---|---|---|
| 连接形态 | 固定六条 XHTTP 长连接，加一条经 A 的控制连接 | 普通方案通常连接数由业务/Mux 决定，单入口下更少、更短；xTUN 六路对同一 SNI/后端长期并发是特征 |
| 双入口 | 同一 SNI 同时连接 A（上行）和 B（回程），都转发到 C | 普通方案通常只有一个入口；同一 SNI 同时指向两个入口是额外关联特征 |
| 控制节奏 | 约 5 ms LaneAck、5 s Ping/Pong、逐帧写入 | 普通浏览器/代理没有这种固定周期的小包 |
| 记录大小 | xTUN 每帧约 1250 B 独立写入；TLS 记录可能偏小且规律 | 普通 XHTTP/HTTPS 大流量常见更大、更不规则的记录（需抓包确认） |
| 内嵌 TLS | 控制连接是 pin 的自签 TLS1.3，位于 VLESS 内部 | 普通 VLESS 也会承载内层 HTTPS，但 xTUN 每次会话启动必有固定内嵌握手 |
| SNI 配置 | 硬编码 `aws-br-cdn.kwai.net`，强制一致 | 普通方案可随时改 SNI/多 SNI；xTUN 改 SNI 要改代码 |
| XHTTP 伪装参数 | 回程只复制 path/host/mode，不复制 padding/session/method 等选项 | 普通方案可用全部 XHTTP 选项统一伪装 |
| VLESS 扩展 | 回程未复制 `encryption` 等 VLESS 选项 | 普通方案按订阅节点配置使用 |
| 入口/后端 | 六路都汇聚到 C 的同一个 XHTTP 入站，单一 UUID/short-id | 普通方案可多节点/多后端分流 |
| 自动回退 | `fallback` 默认 false，无自动多入口切换 | 普通方案依赖客户端策略切换，但配置更自由 |
| 内层保护 | WG + pin TLS + LaneProof + token | 裸 VLESS 无此额外认证；但用户 HTTPS 本身也有内层加密 |
| 攻击面 | 多一套 xtund、自定义帧/认证代码、embedded slot/queue | 组件更少、实现更成熟 |

### 分威胁模型判断

| 威胁 | 更强的一方 | 说明 |
|---|---|---|
| 被动 DPI 识别 | 普通方案略优 | 同外层；xTUN 流量形态更规律、连接更多 |
| REALITY 主动探测 | 相同 | 协议一致，B 的 Realm 只做 TCP 转发 |
| SNI/域名封锁 | 普通方案 | xTUN 固定 SNI 且不可配；普通方案可换 |
| IP/端口封锁 | 相同或普通方案 | 两者都依赖 C 的入口；xTUN 还多了 A/B 两个 relay 入口 |
| 流量统计/机器学习 | 普通方案略优 | 六条长连 + 5 ms/5 s 周期包 + 固定帧长 |
| 未被授权的代理使用 | xTUN 更强 | xtund 有 token、inner TLS pin、LaneProof 绑定 |
| 共享 VLESS 服务器上的流量隐私 | xTUN 更强 | xtund 控制/数据的 inner TLS/WG 使 VLESS 节点无法直接读取内层明文（但 C 仍是同一信任主体） |
| 实现漏洞风险 | 普通方案略优 | 标准实现成熟；xTUN 代码更少经过审计，自定义协议面更大 |

### 结论

在"抗检测/抗封锁"上，**二者不是两种外层安全性：xTUN 直接复用普通 VLESS+REALITY+XHTTP；它的额外结构反而增加特征。** 普通单入口部署是更干净、更可调的基线。xTUN 的优势在内层认证/隔离与双路径性能，不是隐蔽性；如果要提升抗封锁，应优先解决固定 SNI、多入口、伪装一致性、周期控制包和真实环境验证，而不是再叠加一层协议。
