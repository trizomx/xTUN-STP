# xTUN XHTTP6 T1 独立服务器测试包

只在 C 上升级。适用于现有 Debian amd64、systemd、使用内置 WG 的 1.6.0 服务。手机沿用 1.6.0 和原 XHTTP 订阅。原有 A、B、D 转发、证书、WG 配置和端口不变。无需卸载。重启期间所有会话短暂断开。

## 原位升级

断开 VPN，上传压缩包到 C，在 root 终端执行。

```sh
tar xzf xtund-xhttp6-t1-debian-amd64.tar.gz &&
cd xtund-xhttp6-t1 &&
sh install.sh --check &&
sh install.sh &&
sh install.sh --status
```

预检失败请停下，保留原配置。默认每路 512 个待确认帧，最老未确认帧超过 200 ms 时暂停派发。用以下命令查看启动参数和内层 TCP 算法。内层算法记录在首条 TCP 业务连接后出现。

```sh
journalctl -u xtund -n 60 --no-pager | grep -E 'XHTTP6-T1|inner TCP active'
```

## 验收

选择 A+B IPv6 XHTTP，临时开启全局模式，确认六路在线。空闲 15 秒，同一测速目标连续下载 60 秒，停止后再等 15 秒。记录空闲、满载、恢复延迟，峰值、稳定速率、是否断流和六路数。可再测 A+D IPv4 XHTTP 及原 UDP 节点。完成后恢复原模式。1.6.0 无需提供诊断报告。

## 影响范围

本地诊断基线增加 TCP 专项改动，保留 1.6.0 的 UDP 协议和策略。XHTTP 复用内置 WG 与 mipstack BBR，内置会话共享 4 个名额。六路只占一个会话。保留 55 ms 补发判定下限和客户端 75 ms 重排。服务端断路积压容量随窗口增大。此包不更改主机队列和拥塞算法。

XHTTP 内部出口改为 C 直接访问允许的公网 IPv4 目标，绕过原 Xray WG 的出站规则。外层可走 IPv6。若业务必须经原 WG 分流或访问纯 IPv6 目标，请先保留旧版。内置后端初始化失败不会自动切外置。安装失败会尝试回滚。

## 手动恢复

保留安装目录。测试后如需恢复，在该目录执行 `sh rollback.sh`。备份路径 /var/lib/xtun-t1，恢复后才清除本次备份。后续安装其他版本前先回滚 T1。不要混用其他版本的回滚脚本。

本地已用 1.6.0 客户端源码和测试专用回环地址映射验证双栈六路与 UDP。生产二进制未放开回环目标。公网吞吐、真实非对称延迟及 Android 真机待验证。第三方许可见 licenses 和 modules.txt。
