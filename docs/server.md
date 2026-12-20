# 1.0 双机与单机部署

> 历史设计或旧版说明。当前安装与协议要求见 [1.3 升级说明](v1.3.md)。

> 仅供 1.0 历史参考。1.1 请使用 [自签安装说明](v1.1.md)。
两个角色只需一份 xtund。A 是下行 WireGuard 出口，B 是原代理的最后一跳。只有 A 运行 xtund。手机安装 APK 即可。示例均为占位值，本次没有远程部署。

| 位置 | 现有服务 | 新增要求 |
|---|---|---|
| B | 3x-ui 管理的 VLESS、SS2022 或 SSH 等 | 能向 A 发起 TCP 连接，代理策略允许这个目的地 |
| A | 已有可用的 WireGuard 出口 | 运行一个 xtund，接受 B 的 TCP 和手机的 UDP |
| 手机 | Android 8+ ARM64 | 导入订阅、选择带 UDP 下行的节点并授权 VPN |

## 准备 A

1. 确认 WireGuard 已配置每设备独立的 peer、隧道地址、转发和出口路由。普通 WG 的 UDP 端口以下用 51820 表示。xtund 只向本机回环的 WG 端口转交加密数据报，不持有 WG 私钥。不要让其他客户端或并行节点复用同一个 peer，会触发端点漫游。
2. 使用与 CPU 相符的 xtund-amd64 或 xtund-arm64。用非特权账户运行。准备可信 CA 签发的完整证书链与私钥，证书名称默认匹配 WG 的 server。单独生成随机令牌，例如用 umask 077 后执行 openssl rand -hex 32 并将输出写入仅服务账户可读的 token 文件。令牌也放在受保护的订阅里。
3. 双机示例如下。替换地址、证书和路径。TCP 仅需允许 B 的来源，UDP 需要手机能主动访问。通配 UDP 监听要求系统支持双栈，且回包源地址与手机访问的地址相同。多地址机器可指定单个 UDP 地址。

```sh
./xtund-amd64 -listen 192.0.2.10:58800 -udp :58800 \
  -wg 127.0.0.1:51820 -cert /etc/xtun/fullchain.pem \
  -key /etc/xtun/key.pem -token-file /etc/xtun/token
```

4. 在 B 原节点添加以下字段。保留原节点的 dialer-proxy 和原有 WG 节点。示例中 WG 的 server 为 down.example.invalid，替换为 A 的实际域名。双栈域名可选 AAAA 和 A，只有 IPv6 地址时无法尝试 IPv4 UDP。

```yaml
xtun-opts:
  download-proxy: 香港-WG
  upload-server: 192.0.2.10
  relay-port: 58800
  server-name: down.example.invalid
  token: "REPLACE_WITH_RANDOM_ADMISSION_TOKEN"
  fallback: true
```

如果 A 只有共享 IPv4 且没有入站映射，B 可以使用 A 的可达 IPv6 地址或已有私网地址作为 upload-server。若 B 只有 IPv4 且没有到 A 的路径，需要先提供互通链路。1.0 未实现 A 主动反连 B。不能只靠手机配置打通两个互不可达的服务器。

## 同机与回滚

同机时将 -listen 改为 127.0.0.1:58800，upload-server 改为 127.0.0.1，保留证书域名。需确认末跳代理允许访问这一特定地址，容器内的回环地址可能属于不同网络命名空间。无需全面开放代理对本地服务的访问。

撤销时先从订阅移除 xtun-opts，让客户端更新并重连，再停止 xtund，移除专用放行规则并撤销令牌。原代理和 WG 无需重装。共享令牌只用于中转准入，变更需同步客户端并重启中转。没有自动安装、证书续期或防火墙修改。
