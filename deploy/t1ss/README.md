# xtund T1 + 普通 SS

在 C 的 Debian amd64 上，断开手机 VPN 后用 root 在解压目录执行 `sh install.sh`。要求原有 T1 内置 WG 服务运行。进程重启会中断会话。执行 `sh install.sh --show` 仅在可信终端查看口令，`sh install.sh --status` 检查状态。无需更改 3x-ui、证书、A/B/D 转发或旧 SS 38492。安装生成随机端口和独立密码，重启后保留。脚本不改防火墙，建议新 TCP 端口仅允许 SSH 出口 IP。

在订阅中复制原 UDP 回程的 VLESS 节点，保留 xtun-opts 和关联 WG，改为新名称和 type ss，server 为 C 的 IPv4，填入 --show 输出的 port、cipher 和 password。移除原 VLESS、TLS 和 XHTTP 字段，设置 dialer-proxy 为已有 SSH 节点名，在选择组加入新名称。只用新 SS 入口时可省略 dialer-proxy。目标保持 upload-server 127.0.0.1、relay-port 58800，fallback 为 false。SS 接入仅 TCP，内层仍支持 TCP/UDP。此端口仅供 xTUN 使用，任何其他目标均拒绝。

1.6.0 客户端可选 SS 上行加 UDP 回程。原有 XHTTP 上下行保持可用。SS 上行同时使用六路 XHTTP 回程仍需客户端支持独立回程配置。内置 WG 继续使用 C 公网 IPv4 直出。

在同目录执行 `sh rollback.sh` 恢复上版并删除新增的 SS 配置和密码。回滚 T1 前先回滚本包。第三方授权见 licenses 及 modules.txt。
