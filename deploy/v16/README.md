# xTUN 1.6.0 手机测试版

适用范围为 C 已运行 P3 或 P3 BBR 的 Debian amd64 服务。手机为 ARM64，沿用 1.5 alpha2 的应用 ID 和调试签名。测试构建请仅用于自己的设备。

## 更新

保留现有 P3、BBR + fq、3x-ui、端口转发和原订阅。手机先断开。上传压缩包到 C，使用 root 执行以下命令。预检成功后再安装。

```sh
tar xzf xtund-1.6.0-debian-amd64.tar.gz
cd xtund-1.6
sh install.sh --check
sh install.sh
sh install.sh --status
```

脚本仅替换 /usr/local/bin/xtund-p3 并重启 xtund。原程序保存在 /var/lib/xtun-16/previous。启动验证失败会尝试恢复。保留原证书、端口、WG 身份和 Linux 网络设置。原 P3 未安装主机级 BBR + fq 时，本包只提供内层 BBR，不会更改主机队列。

手机覆盖安装 xTUN-1.6.0-arm64.apk，打开原有订阅，选 A+B IPv6 UDP。旧节点的 arq 为 true 且 fec.mode 为 auto 时全部启用，无需增加字段。自动回退沿用订阅配置，测速建议关闭回退并使用全局模式。XHTTP 回程仍走旧六路实现，A、B、D 无需更新。内置 WG 仍只支持单 peer 和公网 IPv4 业务，外层可用 IPv6 或 IPv4。

## 观察与回滚

同一测速目标连续测试三轮，记录稳定速率、峰值、原始与剩余丢包、FEC、重传和混合恢复。混合恢复是 FEC 恢复数的子集，表示收到重传后额外解出的包数。暂缓请求是首轮可由校验片覆盖、延后请求的缺包数，不能直接当成节省的流量。测速结束恢复规则模式。

在解压目录执行 `sh rollback.sh` 恢复这次升级前的服务。回滚不会卸载主机级 BBR + fq，请先完成 1.6 回滚再使用更早版本的回滚脚本。1.6 客户端可以保留，原协议帧未改变。Android 通常会阻止直接降级 APK，卸载会清除本地加密订阅，切勿为服务端回滚卸载手机应用。

## 实现范围

沿用内层 BBR、原有 UDP 认证帧、Reed-Solomon 和选择性重传。自主实现按解码缺口请求原始片、短时重排与自动纠错调节。没有集成 Tsubasa 源码、额外外层拥塞控制器或增量校验片协议。第三方许可见 licenses，依赖版本见 modules.txt。未修改的 mipstack 源码见 https://github.com/MetaCubeX/mipstack/tree/9a80a07eaeb9 。
