# 完整链路的内层 UDP 定速测试

研究分支，Linux 两核 CPU 配额。使用 Xray 25.9.10、仓库的 xtund 和固定版本 Mihomo 适配器。使用原版 WG 接收上限 1，自动 FEC、ARQ，关闭回退。无主动丢包。没有 Android VpnService、公网、额外 SS 出站或 Tsubasa。

客户端通过 IPv4 VLESS + REALITY + XHTTP 建立会话，发出一个内层 UDP 探测包。Xray 的 WG 入站通过 freedom 把它转给本地 UDP 源。源向该映射回送业务包，依次通过 Xray、WG、xtund、模拟 B 和客户端 WG，再从 Mihomo 的 PacketConn 读取。A 上限 7 Mbps，单向增加 20 ms。B 为 IPv6 UDP，回程上限 200 Mbps，回程增加 20 ms，反向绑定增加 150 ms。

## 复现

在仓库根目录设置 XTUN_TEST_XRAY 指向本地 Xray 可执行文件。需要 Go 1.25.5、Python 3 和 scripts/core.sh 所用的 dist/mihomo.tgz。执行 bash labs/full-udp/run.sh。脚本只在临时目录中替换测试文件。每次启动使用独立临时密钥。主测按 50、100、150、200 Mbps 正反顺序运行，各进程 GOMAXPROCS=2。补测仅将各进程改为 1，系统 CPU 配额不变。

每轮预热后按 1250 字节 UDP 负载发送 5 秒，不等待应用确认。调度延迟会导致追赶式突发。最晚收至第 7 秒，按唯一包计数，吞吐分母取 5 秒和最后交付时间的较大者。p50_ms 和 p95_ms 是已收到业务包的单向延迟。echo_rtt_ms 是单次预热响应。wire_load_mbps 为模拟回程入口观测到的 XT4D 字节含 IPv6 和 UDP 头除以 5 秒的等效速率，含修复流量。upload_mbps 为上行桥采样字节按 5 秒换算。套接字丢包是 /proc/net/udp 和 udp6 在预热后和结束后的计数差。link_residual 为纠错后仍缺的外层原始包，不包括 xtund 编号前的损失。

## 结果

[默认调度](results.csv) 两轮平均有效吞吐依次为 46.64、68.32、84.78、74.97 Mbps。150 Mbps 首轮 75,000 个包中，Xray 的 UDP 接收端丢 19,396，xtund 的 WG 接收端丢 12,292，模拟回程收到原始包 43,312，纠错后仍少 1,867，最终交付 41,445。200 Mbps 输入时缺包进一步增加。FEC 和 ARQ 无法恢复进入 xtund 之前丢失的包。

[调度对照](single.csv) 的两轮 150 Mbps 分别交付 69.73 和 93.99 Mbps，改变调度后两处丢包分布变化较大，没有稳定提速。三进程共享同一机器，结果受 CPU 调度、突发和本机接收缓冲影响，无法代表分布式部署上限。
