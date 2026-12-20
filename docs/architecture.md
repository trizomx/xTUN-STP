# 路径与边界

仅在明确配置并调用 xtun 时使用以下路径。无此配置时不启动扩展，保留原生行为。

目标是减少 IPv6 上行绕路对请求和持续下载的影响。以下是待验证设计。

```
Android → IPv4 TCP（候选 VLESS）→ B → A
Android ← IPv6 UDP（加密数据报）← A
Android → IPv6 UDP（绑定与保活）→ A
```

A 有公网 IPv6 和共享 NAT IPv4，B 有公网 IPv4。双机模式由 A 主动向 B 建立经过认证的持久连接，B 只中转。单机模式将 B 的入口与 A 的出口合并。IPv4 外层 TCP 自身有反向确认。所有内层上传、内层 TCP ACK 和内层握手请求走上行路径。IPv6 放行需要同一对端地址、端口和本地套接字，不能假设一次保活永久有效。

优先验证加密数据报隧道。可在端点适配器之间搬运完整 WireGuard 数据报，保持内层端点稳定，避免端点漫游改变方向。Mihomo 可负责节点和分流，后续评估进程内适配器或回环端点。VLESS 负责承载上行时需配置经过认证的安全传输。普通 YAML 链式代理不能把两个独立节点合成一个双向会话。

TCP 头阻塞、B 到 A 的时延、封装 MTU、UDP 丢弃及防火墙状态都会影响性能。下行 UDP 不可用时，先显式报告，再按策略降级双向 IPv4，并向用户显示当前模式。未实现切换前不保证会话连续。

参考 [WireGuard](https://www.wireguard.com/protocol/)、[Mihomo](https://wiki.metacubex.one/config/proxies/wg/) 和 [UDP 使用指南](https://www.rfc-editor.org/rfc/rfc8085.html)。
