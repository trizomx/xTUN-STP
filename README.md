# xTUN

[1.2 规则模式](docs/v1.2.md) 默认按订阅分流，内置 GeoIP 和 GeoSite。此版源码从相邻版本还原，原始 APK 单独归档。

面向普通用户的 Android 双栈代理客户端。目标体验是**安装一个 APK → 导入订阅 → 首次授权 VPN 并连接**。用户不需要手改 YAML、安装 WireGuard、运行第二个 VPN 或配置路由器。

**1.1 自签版**　请使用[全新安装说明](docs/v1.1.md)和[三机模板](configs/selfsigned.example.yaml)，旧版证书参数已移除。

**当前进度**　[1.0 内部构建](docs/v1.md) 已接入 Android VPN、订阅、Mihomo 扩展、自动回退与切网重建。运行效果待验收。双机时仅在 WireGuard 出口运行 [xtund](docs/server.md)。

## 交接导航

| 读者 | 从这里开始 |
|---|---|
| 产品与客户端 | [首次连接、状态和异常](docs/product.md) |
| 订阅维护者 | [节点字段及兼容策略](docs/yaml.md) · [示例订阅](configs/xtun.example.yaml) |
| 内核与服务端 | [集成方案](docs/integration.md) · [网络架构](docs/architecture.md) · [会话草案](docs/protocol.md) |
| 部署维护者 | [单机、双机部署设计与回滚](docs/server.md) |
| 开发与测试 | [环境与构建](docs/build.md) · [测试验收](docs/testing.md) · [参考源码与许可证](docs/references.md) |
| 新 Codex 任务 | [开发约定](AGENTS.md) · [按阶段实施](docs/roadmap.md) |

## 需要验证的问题

家庭宽带 IPv6 去程绕路，IPv6 下行正常。目标是通过 IPv4 TCP 上传业务和内层确认，使用 IPv6 UDP 接收加密数据报。手机主动建立 IPv6 回包状态。IPv4 TCP 本身仍有反向确认，IPv6 也有少量绑定与保活。受限时回退到已授权的 IPv4 通道。

**没有配置 xtun 就不做额外处理。** 普通订阅直接走 Mihomo 原流程，不插入节点、不改写规则、不发起额外探测。在原代理节点添加 [`xtun-opts`](docs/yaml.md)，通过 `download-proxy` 引用已有 WireGuard 节点。非对称传输需要配套内核和服务端，详见交付说明。尽量保留原节点名、策略组、规则、DNS 和订阅来源，升级前检查协议过滤条件。

## 新任务启动语

> 阅读 AGENTS.md 和 docs/roadmap.md，先执行 bash scripts/check.sh 并检查 CI。按照第一个未通过的里程碑推进，保留 Android 单 APK 和原 YAML 兼容目标。先交付可复现的测试，再报告哪些结论需要真机实测。不要把实验程序部署到公网。

[查看构建记录](https://github.com/trizomx/xtun/actions/workflows/verify.yml)
