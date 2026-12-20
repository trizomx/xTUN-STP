# xtun

Android 双栈非对称传输实验。目标是在家庭宽带 IPv6 去程绕路时，让业务上行和内层 TCP 确认经 IPv4 发送，保留 A 到手机的 IPv6 下载线路。

**状态**　仓库初始化阶段。尚未实现生产隧道，也没有真机性能结论。请勿用真实密钥或生产流量测试。

## 从哪里开始

- [开发环境与构建](docs/build.md) 介绍 Codex Cloud、GitHub Actions、APK 和 Linux 测试程序。
- [架构与边界](docs/architecture.md) 解释双机和单机拓扑、保活与回退。
- [传输设计草案](docs/protocol.md) 区分实验数据和正式会话。
- [验证计划](docs/testing.md) 列出每阶段的通过条件。
- [Codex 开发约定](AGENTS.md) 记录约束和下一步。

## 给新 Codex 任务的启动语

> 先读 AGENTS.md 和 docs 下的文档，运行已有测试，检查最近一次 CI。下一步先用 Android 真机和受控测试端验证 IPv6 UDP 回包窗口与双栈路径，补齐可重复测试。没有真机时请标记待测。保留当前测试基线，不部署到公网，不提交凭据。

当前只验证方向选择和工具链。实际连接质量取决于 IPv4、B 到 A、IPv6 下行及各段排队，不能把设计目标当作测速结果。
