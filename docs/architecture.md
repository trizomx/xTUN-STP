# 路径与边界

> 历史设计或旧版说明。当前安装与协议要求见 [1.3 升级说明](v1.3.md)。

仅在明确配置并调用 xtun 时使用以下路径。无此配置时不启动扩展，保留原生行为。

目标是减少 IPv6 上行绕路对请求和持续下载的影响。以下是待验证设计。

```
Android → IPv4 TCP（候选 VLESS）→ B → A
Android ← IPv6 UDP（加密数据报）← A
Android → IPv6 UDP（绑定与保活）→ A
```

1.0 由 B 通过原代理连接 A 的 TLS 入口，A 和 B 也可合并。A 主动反连 B 属于未来方案。IPv4 外层 TCP 仍有反向确认，内层 ACK、握手和上传经原代理，UDP 绑定和保活由手机主动发出。

优先验证加密数据报隧道。可在端点适配器之间搬运完整 WireGuard 数据报，保持内层端点稳定，避免端点漫游改变方向。Mihomo 可负责节点和分流，后续评估进程内适配器或回环端点。VLESS 负责承载上行时需配置经过认证的安全传输。普通 YAML 链式代理不能把两个独立节点合成一个双向会话。

TCP 头阻塞、B 到 A 的时延、封装 MTU、UDP 丢弃及防火墙状态都会影响性能。下行 UDP 不可用时，先显式报告，再按策略降级双向 IPv4，并向用户显示当前模式。未实现切换前不保证会话连续。

参考 [WireGuard](https://www.wireguard.com/protocol/)、[Mihomo](https://wiki.metacubex.one/config/proxies/wg/) 和 [UDP 使用指南](https://www.rfc-editor.org/rfc/rfc8085.html)。
