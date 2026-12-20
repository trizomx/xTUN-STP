# Android 0.2 订阅预检

这是 ARM64 Android 调试包，最低 Android 8。页面读取默认网络的本地地址，不能判断公网可用性。内置的 Mihomo 节点解析器只做离线预检。此版本不请求 VPN 授权，不启动代理，也不接管系统流量。

## 体验预检

1. 选择「预览示例订阅」。App 从混合示例载入三条节点，在内存中用临时值替换 WireGuard 密钥占位符。预期看到「香港01」引用「香港-WG」并允许回退。普通节点不显示下行。
2. 选择「选择 YAML 文件」打开本机订阅。支持 UTF-8 单文档 YAML，最多 1 MiB、512 个内联节点。仅展示名称、类型、直接拨号依赖、下行引用和回退设置。退出页面后不保存本次预览。
3. 导入未修改的仓库混合示例。预期因密钥占位符被拒绝，之前的预览保留。导入普通示例应显示一个普通节点。

本版识别 ss、ssh、vless、vmess、trojan、wireguard、http、socks5。订阅中的外部提供器、SSH 本地私钥路径、多对端 WG 和经代理拨号的 WG 下行尚不支持。预检只验证节点构造和部分引用关系，无法验证凭据是否有效、服务端是否支持 xtun 或规则是否生效。只导入可信文件，节点名本身不应包含凭据。

## 实现范围

- 选择现有 Kotlin 工程。FlClash 需要 Flutter 及 prism_ui 和 concord 两个 SSH 子模块，单独维护还需跟踪内核接口与各组件许可。本次不引入第二套界面。
- 构建脚本校验锁定的 Mihomo 源码包，解压至隔离目录，把 core/adapter 的扩展与上游 adapter 包一起编译。core/inspect 使用上游 ParseProxy 逐个构造并关闭节点，不启动配置中的监听器或订阅更新。仅显式配置扩展时调用 XTunLinks。上游通用命令的解析入口没有改动。
- Android 通过私有进程的标准输入传入订阅，读回精简 JSON。可执行文件随 APK 放在原生库目录，由系统安装器解压。它是一次性预检程序，不是流量转发进程。设备上执行及不同系统版本的兼容性需要真机复核。
- 当前不实现连接按钮、上行封装、认证绑定、回退和持久化。下一次数据面集成须先确定客户端与配套服务端的协议及设备凭据生命周期，再验证 VpnService 保护、DNS、路由与切网。不得把预检通过标为已连接。

## 构建与复现

在仓库根目录执行。须先配置 Go 1.25.5、JDK 17、Gradle 8.11.1 和 Android SDK 35。首次构建需要 curl、tar、sha256sum 和 Go 模块源。core 目录是上游源码覆盖层，单独的 go.mod 用于隔离仓库的标准库自检模块。请在构建脚本准备的源码树内测试。

```bash
bash scripts/check.sh
bash scripts/core.sh test
dist/inspect < configs/standard.example.yaml
bash scripts/android.sh
```

Android 构建自动调用 scripts/core.sh android。Mihomo v1.19.35 源码与许可证见[固定版本记录](references.md)。APK 的 assets/Mihomo-LICENSE.txt 保存上游 GPLv3 文本。正式分发前仍需提供对应源码、依赖许可和构建材料。
