# xTUN 版本记录

## 主线开发进展

- Alpha3 研究归档了 [18 轮本地对照](labs/window-audit/README.md)。下一项先测两种回程共用的用户态 TCP 路径。
- [1.5.0-alpha2](docs/v1.5-alpha2.md) 将六路回程迁到 XHTTP，支持 IPv4 和 IPv6。升级时需同步调整中转的 TCP 目标。保留 UDP。卸载脚本增加显式强制模式。
- [1.5.0-alpha1](docs/v1.5.md) 记录早期独立 TCP 入口，仅作历史参考。

## [1.4.0 预发布版](https://github.com/trizomx/xtun/releases/tag/v1.4.0)

新增 FEC 后的有限选择性重传、尾部缺包提示、补回计数和回退状态。需同步升级两端，详见 [使用说明](docs/v1.4.md)。

## 已归档版本

原有预检与方案提交保留在主线。后续按可核实的开发阶段整理提交，Git 时间表示此次归档时间。0.2 离线预览的说明见 [预检记录](docs/preview.md)，完整 VPN 从 1.0 开始发布。

| 版本 | 开发内容 | 来源及配套 |
| --- | --- | --- |
| [1.0.0](https://github.com/trizomx/xtun/releases/tag/v1.0.0) | Android VPN、Mihomo 扩展、UDP 回程、自动回退和切网恢复 | 从 1.0 源码归档恢复。搭配 1.0 xtund 和原证书方式 |
| [1.1.0](https://github.com/trizomx/xtun/releases/tag/v1.1.0) | 自签身份、指纹校验、Alpine 安装、Debian 安装与卸载 | 从 1.1 归档和 Debian r3 脚本恢复。搭配 1.1 xtund |
| [1.2.0](https://github.com/trizomx/xtun/releases/tag/v1.2.0) | 规则模式、策略组、地理库、链式预热和连接诊断 | 原始 APK 保留。源码由相邻版本和构建记录还原，未验证逐字节复现。沿用 1.1 xtund |
| [1.3.0](https://github.com/trizomx/xtun/releases/tag/v1.3.0) | 回程分组纠错、会话认证、去重、反馈、统计与升级工具 | 使用 1.3 工作区源码与对应安装包。帧版本升为 3，需同时升级两端 |

各版本均为内部预发布。安装包来自留存产物，独立的 release-archive 分支按版本保存并校验附件。日常开发使用 main。签名私钥和实际订阅不在仓库中。
