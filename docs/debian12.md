# C 服务器 · Debian 11 / 12 全新安装（systemd 247+）

> 历史设计或旧版说明。当前安装与协议要求见 [1.3 升级说明](v1.3.md)。

仅在使用 systemd 的 C 上以 root 执行。支持 amd64、arm64。将安装包上传到 /root 后执行以下命令。

```sh
cd /root
tar -xzf xtund-1.1-debian-r3.tar.gz
cd xtund-1.1-debian-r3
sh install-debian12.sh
```

脚本校验文件，在 /etc/xtun/identity.pem 生成自签身份，通过 systemd 的 LoadCredential 将只读副本交给低权限服务，启用开机自启并打印 xtun-opts。将这段内容放在原 XHTTP 节点内，与 xhttp-opts 同级。指纹可用 /usr/local/bin/xtund -print-pin 重新查看。不要分享身份文件。更换证书后需重启服务并同步订阅指纹。

A 保持 TCP 50001 转发。B 将 UDP 58800 有状态双向转发至 C 的 IPv6 UDP 58800。C 防火墙应允许 B 到这个 UDP 端口。确认 C 的 XHTTP 末跳允许连接 127.0.0.1:58800 TCP，3x-ui 的 WG 接受本机 127.0.0.1:45399 UDP。若服务在容器中，注意回环地址的网络命名空间。脚本不会编辑防火墙和 3x-ui。手机使用 1.1 ARM64 APK，选择 netlab xhttp。模板需替换占位符。

```sh
systemctl status xtund --no-pager
journalctl -u xtund -n 50 --no-pager
systemctl restart xtund
# 停止并取消自启
systemctl disable --now xtund
```

本包仅完成打包及文件核对，尚未在服务器运行验证。

## 卸载

在新版解压目录内以 root 执行 `sh uninstall-debian12.sh`。脚本文件名中的 12 沿用历史命名。

- 选 1 停止并禁用服务，删除 systemd 单元和程序。保留 /etc/xtun/identity.pem 和校验标记。使用新版安装脚本可自动复用原证书。也可再次运行卸载脚本选 2 清除。
- 选 2 输入 DELETE 删除上述组件、证书、私钥及校验标记。重装生成新身份，需更新订阅指纹。选 0 或输入不匹配时取消。
- 不动 3x-ui、WG、端口转发、防火墙、其他文件、系统日志、备份和下载的安装包。普通模式若发现程序、单元文件或保留的身份与预期不符，停止并提示手动核对。卸载后请从订阅移除 xtun-opts，或恢复中转后再使用。

普通卸载在完整安装包目录执行 `sh uninstall-debian12.sh`。若服务文件已修改或版本不同，可单独下载新版脚本，核对目标主机后执行 `sh uninstall-debian12.sh --force`。强制模式跳过包校验及版本比对，仍检查服务来源、符号链接和身份文件。选 1 保留证书与回程配置。选 2 并输入 `DELETE` 删除身份和 `xtund.service.d/50-tcp-return.conf`。其他自定义文件及备份保留。
