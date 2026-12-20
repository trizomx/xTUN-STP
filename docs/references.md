# 源码与协议参考

以下为选型依据。列出链接不代表已经引入、获得额外授权或完成兼容验证。

## 内核和客户端

- Mihomo [v1.19.35](https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.35) 固定参考提交 `af0c8cd6fe314e01cad8bb6bfbe3df717262a1a0`。核对 [go.mod](https://github.com/MetaCubeX/mihomo/blob/af0c8cd6fe314e01cad8bb6bfbe3df717262a1a0/go.mod)、[节点解析分派](https://github.com/MetaCubeX/mihomo/blob/af0c8cd6fe314e01cad8bb6bfbe3df717262a1a0/adapter/parser.go)、[出站目录](https://github.com/MetaCubeX/mihomo/tree/af0c8cd6fe314e01cad8bb6bfbe3df717262a1a0/adapter/outbound) 和 [LICENSE](https://github.com/MetaCubeX/mihomo/blob/af0c8cd6fe314e01cad8bb6bfbe3df717262a1a0/LICENSE)。不要根据默认分支名称或仓库首页判断该版本的代码和许可。
- FlClash 旧地址已跳转至 [concord-net/FlClash](https://github.com/concord-net/FlClash)。参考提交 `75e06dad8d33cb9967868e1c9e45e313b7fc7b99`。先检查 [子模块](https://github.com/concord-net/FlClash/blob/75e06dad8d33cb9967868e1c9e45e313b7fc7b99/.gitmodules)、SSH 地址的云端可用性、内核接口与 [LICENSE](https://github.com/concord-net/FlClash/blob/75e06dad8d33cb9967868e1c9e45e313b7fc7b99/LICENSE)。尚未选定为正式 UI。
- [Clash Meta for Android](https://github.com/MetaCubeX/ClashMetaForAndroid) 供对照安卓宿主实现。[Android VPN 指南](https://developer.android.com/develop/connectivity/vpn) 涵盖单 VPN、授权与底层套接字保护。
- [WireGuard Android](https://github.com/WireGuard/wireguard-android)、[wireguard-go](https://github.com/WireGuard/wireguard-go) 供比较平台接入和隧道实现。只嵌入必要组件。

## 配置与网络

- [Mihomo 策略组](https://wiki.metacubex.one/config/proxy-groups/)、[VLESS](https://wiki.metacubex.one/config/proxies/vless/)、[WireGuard](https://wiki.metacubex.one/config/proxies/wg/)、[dialer-proxy](https://wiki.metacubex.one/config/proxies/dialer-proxy/) 用于核对标准行为。xtun 字段由本项目拟议。
- [XHTTP 讨论](https://github.com/XTLS/Xray-core/discussions/4113) 和 [双服务器案例](https://github.com/XTLS/Xray-core/discussions/4271) 用于比较应用层分离。下行独立连接仍有反向控制流量。
- [Hysteria 2](https://v2.hysteria.network/docs/developers/Protocol/) 基于 [QUIC](https://www.rfc-editor.org/rfc/rfc9000.html#section-13.2)，不能把 UDP 直接等同于没有确认。对比 [WireGuard 协议](https://www.wireguard.com/protocol/)、[TCP](https://www.rfc-editor.org/rfc/rfc9293.html)、[UDP 使用指南](https://www.rfc-editor.org/rfc/rfc8085.html) 和 [IPv6 家庭网关过滤建议](https://www.rfc-editor.org/rfc/rfc6092.html)。具体防火墙行为仍需实测。

## 引入与分发检查

核对过的 Mihomo 和 FlClash 提交均附有 GPLv3 文本。引入前逐项记录版本、上游地址、实际文件许可、修改和子模块许可。分发前对照所用代码的许可证核实版权声明、许可文本、对应源码与构建材料的交付方式。独立核对图标、品牌和字体。预检构建在临时目录中将 core/adapter 和 core/inspect 与上述锁定的 Mihomo 源码共同编译。1.0 通过 scripts/overlay.py 在临时目录修改节点装配、WireGuard 传输选择和 Android UID 处理，加入 core/outbound 和 internal/link。仓库未选定整体许可证。
