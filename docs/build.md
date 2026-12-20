# 云端环境与复现

## 1.4 构建

在仓库根目录执行 `bash scripts/build-1.4.sh`。需要 Linux、Go 1.25.5、JDK 17、Gradle 8.11.1 和 Android SDK 35。脚本会构建两种 Linux 架构的 xtund 和 Android ARM64 调试包，并在 dist/v1.4 输出压缩包与 SHA256SUMS。首次构建需下载依赖。本地新生成的调试签名可能无法直接覆盖安装归档版。

校验下载的附件时，将同一版本全部附件与校验表放在单独目录运行 `sha256sum -c SHA256SUMS`。仅下载 APK 时，可直接对照表中同名文件的摘要。发布分支上传留存产物，不使用 CI 临时签名覆盖历史 APK。

## Codex Cloud

在 Codex 的「设置 → Codex Cloud → 环境」创建可复用环境，选择 GitHub 私有仓库 trizomx/xtun。使用下列说明配置后，在预览工作区验收再发布。新任务选择保存的环境。也可先用默认云环境选仓库执行 Go 测试。

> 环境命名为 xtun-dev。使用 Linux x86_64、Git、Bash、Go 1.25.x、JDK 17 和 Gradle 8.11.1。配置 Android 命令行工具和 ANDROID_HOME，安装 platforms;android-35、build-tools;35.0.0 和 platform-tools，按组织授权处理 SDK 许可。进入 xtun 仓库根目录，运行 bash scripts/check.sh 和 bash scripts/android.sh，检查输出。保留 Gradle 缓存。无需部署、开放端口或配置生产密钥。

依赖安装需要可访问 Gradle 分发站、Google Maven、Android SDK 下载站、Gradle 插件库及 Maven Central 等源。根模块依赖见 go.mod 和 go.sum，Mihomo 依赖由固定源码归档锁定。NDK 和 gomobile 留到 Go 与安卓绑定阶段再锁定。可复用云环境需要在 Codex 中另行发布，仓库里的 devcontainer.json 只给 Codespaces 等兼容工具使用。

## GitHub Codespaces 与 Actions

Codespaces 从 main 创建，.devcontainer 提供 Go、JDK 和 Gradle，创建后执行 Go 自检。镜像未预装 Android SDK，Android 默认交给 Actions。运行脚本前检查 go version、java -version、gradle --version 及 ANDROID_HOME。项目暂用固定版本的外部 Gradle。

在 [Actions](https://github.com/trizomx/xtun/actions/workflows/verify.yml) 查看 Verify xtun。push、PR 或 Run workflow 触发。私有仓库使用托管运行器可能消耗账号额度。作业结束后在 Artifacts 下载压缩包。

| 命令 | 产物 | 用途 |
|---|---|---|
| bash scripts/check.sh | dist/xtun-selftest-{amd64,arm64} | Linux 回环自检，未实现公网服务 |
| bash scripts/core.sh test | dist/inspect | 在固定版本 Mihomo 源码树测试节点预检 |
| bash scripts/android.sh | android/app/build/outputs/apk/debug/app-debug.apk | ARM64 VPN 调试包，纯构建参见 [1.0](v1.md) |

Linux 选择架构匹配的文件，解压后按需 chmod +x 再运行。安卓可用 adb install -r app-debug.apk。不同 CI 运行的调试签名可能不同，覆盖安装可能失败。不要把调试 APK 当作正式发布包。

[Codex 环境说明](https://learn.chatgpt.com/docs/environments/cloud-environments) · [Android VPN 开发文档](https://developer.android.com/develop/connectivity/vpn)
