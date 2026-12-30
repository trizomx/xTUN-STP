# xTUN 测试构建归档

按阶段保留原始测试包和 SHA256SUMS。Android 包为 ARM64 测试版，含调试签名。此分支不自动发布正式 Release。使用前在对应目录执行 `sha256sum -c SHA256SUMS`。

- alpha1 为早期六路 TCP 回程测试，见 [历史说明](https://github.com/trizomx/xTUN-STP/blob/research/tsubasa-split/docs/v1.5.md)。
- alpha2 使用 XHTTP 六路回程并保留 UDP，force 压缩包附带更新的卸载工具，见 [部署说明](https://github.com/trizomx/xTUN-STP/blob/research/tsubasa-split/docs/v1.5-alpha2.md)。
- p3 为 Debian amd64 内置 WG 测试包。保留运行中的 alpha2 服务和 3x-ui WG 入站，手机沿用 alpha2。先读 [升级与回滚说明](https://github.com/trizomx/xTUN-STP/blob/research/tsubasa-split/deploy/p3/README.md)。
- [p3-bbr](p3-bbr/) 为 P3 原位升级包。沿用 alpha2 APK。安装前请阅读 [主机队列变更和回滚说明](https://github.com/trizomx/xTUN-STP/blob/research/tsubasa-split/deploy/p3-bbr/README.md)。
- [1.6.0](v1.6.0/) 包含 Android ARM64 和 Debian amd64 测试包，见[实验记录](https://github.com/trizomx/xTUN-STP/tree/research/xtun-1.6/labs/v16)和[升级与回滚](https://github.com/trizomx/xTUN-STP/tree/research/xtun-1.6/deploy/v16)。

## 六路 TCP 专项测试

[T1](tcp/T1/) → [T1-SS](tcp/T1-SS/) → [Android T2](tcp/T2/)。按交付顺序归档。每个目录均提供 SHA256SUMS。T1-SS 的 src 压缩包为源码，部署请选择 Debian amd64 包。手机为 ARM64 测试签名，安装前请阅读[源码、升级和回滚索引](https://github.com/trizomx/xTUN-STP/blob/research/tcp-xhttp6/labs/tcp-xhttp6/mobile.md)。私人订阅不随包分发。
