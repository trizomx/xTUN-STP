# P3 BBR + fq 升级

仅用于已运行 P3 的 Debian amd64 C 服务器。保留旧服务和配置。上行、手机 APK、订阅、证书、WG 身份和 XHTTP 回程实现不变。升级时短暂断线。

- 内层 TCP 从 mipstack CUBIC 改用 BBR，沿用内置按流公平队列及连接级 pacing。每个会话首次 TCP 连接记录实际算法。原生 UDP 业务不经过此控制器。
- 完整升级同时在 C 全机设置新建 TCP 的默认算法 bbr 和默认队列 fq，对默认 IPv4 出口网卡应用 Linux sch_fq。影响同机其他服务，替换队列可能短暂丢包。所有隧道流共用的外层 UDP socket 不会按内层连接被 Linux 分开。没有设置 UDP 固定限速。
- 需要 root、systemd、iproute2、procps 和内核 BBR、sch_fq 支持。默认通过 IPv4 路由查询识别网卡，多网卡可指定 IFACE。只接管默认句柄 0: 的 fq_codel、pfifo_fast、cake 或沿用已有 fq，遇到其他队列停止。先检查 tc qdisc show，使用自定义整形或依赖 CAKE 时建议只升级内层。
- 解压后执行 sh install.sh --check 预检原版和队列。执行 sh install.sh 完整安装，启动时由 xtun-p3-bbr.service 重新应用，校验内核和实际队列。失败尝试回滚。只改内层可单独使用 sh install.sh --inner-only，跳过 Linux 调整。不要重复安装。
- 手机重连 UDP 节点，访问 TCP 网站后执行 sh install.sh --status，检查 Linux TCP=bbr、default_qdisc=fq、出口=fq 和 inner TCP active: cc=bbr。内层模式只检查服务日志。
- 在本目录执行 sh rollback.sh 回到上一个 P3。备份在 /var/lib/xtun-p3-bbr，保留目录直至回滚。需要退至 alpha2 时先回滚此次升级，再用原 P3 回滚脚本。
- 源码构建使用 bash deploy/p3-bbr/build.sh。依赖许可见 licenses 和 modules.txt。mipstack 原始代码 https://github.com/MetaCubeX/mipstack/tree/9a80a07eaeb9 。
