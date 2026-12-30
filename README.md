# xTUN

[TCP 测试进展与安装索引](labs/tcp-xhttp6/mobile.md) · T1、T1-SS、Android T2。手机反馈下行达到约 100 Mbps，持续时间待核实。

[六路 XHTTP TCP 预研](labs/tcp-xhttp6/README.md) · UDP 验收后，计划在 1.6.3–1.6.4 合入。

[1.6.0 更新和回滚](deploy/v16/README.md) · [纠错对照数据](labs/v16/README.md)

[P3 BBR + fq 升级](deploy/p3-bbr/README.md) · 需要已运行的 P3。 · [手机实测](labs/p3-bbr/README.md)

[P3 内置 WG 手机测试包说明](deploy/p3/README.md) · 仅升级 C 的 UDP 后端。 · [历次测试构建](https://github.com/trizomx/xTUN-STP/tree/research/test-builds) · [实验索引](labs/README.md)

[Tsubasa UDP 分离实验](labs/tsubasa/README.md) · 研究分支，正式版未接入。

[Alpha3 实验数据](labs/window-audit/README.md) · [当前优先研究 xtund 内置 WG](docs/roadmap.md)。正式版参数未变。

[历史研究数据和 Tsubasa 对照](labs/history/README.md)

[Debian 卸载与强制卸载](docs/debian12.md#卸载)

Android 8 及以上版本的 ARM64 代理客户端。xTUN 基于 Mihomo，使用 Android VPN 接管流量。订阅中的普通节点沿用原出站，带 `xtun-opts` 的节点可将上行和回程分到不同链路。

**[1.4.0 升级指南](docs/v1.4.md)** · FEC 后有限选择性重传，交付配置关闭回退。

**[下载 1.4.0 预发布版](https://github.com/trizomx/xtun/releases/tag/v1.4.0)** · [版本记录](CHANGELOG.md) · [构建与校验](docs/build.md)

## 安装与升级

1. 在 [Releases](https://github.com/trizomx/xtun/releases) 下载对应版本的 ARM64 APK。仓库内的安装包是内部调试版。下载后可用同页的 SHA256SUMS 校验。
2. 先断开客户端，在 C 上[升级 xtund](docs/v1.4.md)。1.4 的客户端和服务端需要配对使用，关闭 FEC 也不能与旧协议互通。
3. 在手机上安装 APK，导入自己的 YAML，选择规则模式并授权 VPN。参考[三机配置模板](configs/selfsigned.example.yaml)填写节点和指纹。模板仅含占位符，勿把实际订阅、密钥或证书私钥提交到仓库。

## 三机链路

| 位置 | 职责 |
| --- | --- |
| A | 接收手机 IPv4 上行，将 TCP 连接转到 C 的代理入口 |
| B | 有状态转发 IPv6 UDP，保持回包的地址和端口一致 |
| C | 运行上行代理、xtund 和 WireGuard 入站。xtund 默认在回环 TCP 58800 和 UDP 58800 工作，安装包的 WG 后端为回环 UDP 45399 |

手机主动建立 UDP 映射。上行业务和内层确认经 A 到 C，WG 加密数据经 B 返回。外层 TCP 仍有确认流量，UDP 也需要绑定和保活。面板 RTT 来自上行 Ping 和 UDP Pong，未包含末端代理与目标站点耗时。

## 功能与限制

- [规则模式](docs/v1.2.md) 支持内联节点、策略组和离线 GeoIP / GeoSite。未配置 xTUN 的节点不会发起回程探测。
- [FEC 设置](docs/v1.3.md) 支持自动、固定和关闭。纠错会增加流量，不能解除带宽限制。公网丢包恢复和切网表现仍待验收。
- [会话协议](docs/protocol.md) · [订阅字段](docs/yaml.md) · [源码与许可证](docs/references.md) · [验证计划](docs/testing.md) · [开发记录](docs/roadmap.md)

旧版文档和原始安装包按版本保留。需要复现旧环境时从[版本记录](CHANGELOG.md)进入相应标签，避免混用脚本。

## 1.5 传输研究

[1.5.0-alpha2 试用指南](docs/v1.5-alpha2.md) 复用 XHTTP 入站，替换旧 TCP 回程。

[1.5.0-alpha1 本地试用指南](docs/v1.5.md) 支持六路 TCP 回程，默认仍用 UDP。

[多路 TCP 实验记录](labs/tcp-inner/AUTH.md)和[复现方法](labs/tcp-inner/README.md)仅用于本地研究。当前发布版仍使用 UDP 回程。
