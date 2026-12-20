# xtun 开发约定

阅读 README.md、docs/architecture.md、docs/protocol.md、docs/testing.md 和 docs/build.md。以当前仓库和可重复的测试结果为准，使用中文更新文档。

## 起步
1. 运行 bash scripts/check.sh。需要 IPv6 回环，缺失时报告环境限制。
2. 若有 Android SDK，运行 bash scripts/android.sh。没有 SDK 时查看 Actions 的 android 作业，不能以 Go 测试代替。
3. 下一项工作是双栈探测原型。在用户控制的设备之间先测 IPv6 UDP 回包与保活，分别记录外层 TCP 确认和内层确认的路径，再集成 WireGuard 和 Mihomo。未授权时只用回环或隔离测试网，不部署服务。
4. 每次改动提供可复现的命令、观察结果和未验证项。保持脚本和 CI 一致，Go 使用 gofmt。新增依赖固定版本、检查许可证和平台兼容性。

## 不变量
- Android 无 Root，单一 VpnService，底层套接字需 protect，切网时重建绑定。Mac 是开发机。
- 用户仅要求解决 IPv6 去程绕路。IPv6 入站默认受限，不能假设可修改防火墙。允许出站保活。
- VLESS/TCP 是上行候选。不要把 HY2、XHTTP 或 dialer-proxy 当作已经实现 ACK 改道。优先复用成熟的认证与加密实现。
- 禁止提交密钥、订阅、真实地址、抓包、签名文件。CI 仅构建和测试，不自动发布或部署。
