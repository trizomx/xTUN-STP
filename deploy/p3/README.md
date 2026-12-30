# xTUN P3 内置 WG 手机测试版

当前源码构建已启用内层 BBR。原始归档包使用默认 CUBIC。已安装 P3 时直接使用 [BBR + fq 升级](../p3-bbr/README.md)，无需先回滚。

**升级前请保留正在运行的原版 xtund，无需卸载。** 如果已经安装过 P3，先在原 P3 目录执行 `sh rollback.sh`，确认原版服务恢复后再安装。

只在 C 的 Debian 11/12 amd64 上升级，要求原版 1.5 alpha2 默认 systemd 服务正常，已安装 Python 3。保留 3x-ui 的 XHTTP 和 WG 入站，A、B、D 无需改动。升级和回滚会短暂断开现有连接。请保留解压目录。

```sh
sh install.sh --check
sh install.sh
journalctl -u xtund -n 12 --no-pager
```

预检通过后安装。日志中应出现 `UDP backend: embedded WG (IPv4 direct)`。如需撤销，在此目录执行 `sh rollback.sh`。安装脚本检查启动状态和进程路径，启动检测失败会尝试恢复原服务。节点访问失败时需手动回滚。原程序、证书和主服务文件保持原样。

继续使用 1.5 alpha2 Android 和原先可用的四节点订阅。先断开重连，选 A+B IPv6 UDP，确认网页和 DNS，测速时切全局避免命中直连规则。再切 A+D IPv4 UDP 和 XHTTP 对照。不要开启 fallback。建议记录相同测速服务器的 30 秒持续速度、延迟、丢包、FEC 和 ARQ。

## 范围与凭据

- UDP 回程由 xtund 内置 wireguard-go + mipstack 终止 WG，直接从 C 连接公网 IPv4 TCP/UDP。外层 IPv6 与 IPv4 均保留。XHTTP 六路回程仍经原机 127.0.0.1 UDP 45399。未集成实验客户端批量优化或 Tsubasa。
- UDP 节点的业务出口绕过 Xray 的 WG 出站路由、审计及限额。仅供个人测试。屏蔽内网、回环、链路本地与会话建立时的本机地址等，暂不支持同机 SS、内层 IPv6 或 ICMP 转发。每个会话最多 256 条转发流，最多 4 个会话。
- 导入器本机只读 /usr/local/x-ui/bin/config.json，可通过 XRAY_CONFIG 指定路径。只导入 45399 的服务端 WG 私钥和唯一匹配 10.0.0.2/32 的客户端公钥，不支持 PSK。复制到 /etc/xtun/p3.json，root 0600，经 systemd LoadCredential 交给 xtund。修改或吊销原 peer 后必须立即回滚或重新导入，副本不会自动同步。回滚删除副本。请勿上传任何密钥文件。
- 许可见 licenses 目录。依赖版本见 modules.txt，mipstack 使用未修改的上游源码 https://github.com/MetaCubeX/mipstack/tree/9a80a07eaeb9 。

## 复现

仓库根目录执行 `bash scripts/check.sh`。准备固定 Mihomo overlay 和 Xray 25.9.10 后执行 `CORE=/path/to/core REAL_XRAY=/path/to/xray bash labs/embedded-wg/phone-smoke.sh`。只在测试 overlay 中把 192.0.2.1 映射到回环。实测两种外层地址均通过 64 KiB TCP 回显和 10 次 1250 字节 UDP 回显。未验证真机、公网吞吐或实际 systemd 重启。

使用 Go 1.25.5 执行 `bash deploy/p3/build.sh`，输出在 dist 目录。原始手机测试包保存在 [测试构建分支](https://github.com/trizomx/xTUN-STP/tree/research/test-builds/p3)。归档包来自本轮提交前的工作树，后续重建的版本信息、文档和压缩时间可能不同。安装与失败恢复已在临时目录使用模拟 systemctl 验证。
