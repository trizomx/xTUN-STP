# UDP 接收缓冲对照

沿用[完整链路](../README.md)的 150 Mbps 内层 UDP 测试，每轮 75,000 个业务包，5 秒定速，7 秒截止。Xray 25.9.10、Go 1.25.5、两核配额，客户端和服务端同机，未人工丢包。A 上限 7 Mbps，B 上限 200 Mbps。保持默认接收批量、自动 FEC 和 ARQ。研究代码只用于回环，未修改正式版。

选项名 b 后三位依次表示 Xray 的 freedom 出站 UDP 接收端、xtund 从 WG 收包的套接字和 Mihomo 回程 UDP 接收端。0 保留默认，1 申请 512 KiB 的 SO_RCVBUF。实验机默认接收缓冲 212992 字节。Linux 对显式申请值通常加倍记账。Xray 通过测试专用 echo 出站的 customSockopt 设置，xtund 通过 Go overlay 设置，客户端使用既有 BIG 开关。没有修改全局网络参数。测试机采样中，启用 Xray 选项后其 UDP 接收队列可超过 1,000,000 字节。

## 复现

仓库根目录执行，需已下载 scripts/core.sh 指定的 dist/mihomo.tgz，并准备好与上面一致的本地 Xray。LAB 下的临时目录存放构建产物及运行日志。

```sh
export LAB=$(mktemp -d)
export REAL_XRAY=/absolute/path/to/xray
bash labs/full-udp/buffers/prepare.sh
cd labs/full-udp/buffers
bash matrix.sh > "$LAB/rows"
{ printf 'round,case,'; head -1 ../results.csv; cat "$LAB/rows"; } > "$LAB/trials.csv"
python3 summarize.py < "$LAB/trials.csv"
```

[原始数据](results.csv) 每组 3 轮。吞吐取均值，延迟取每轮单程 P95 的中位数。缺包及 100 ms 内到达比例按每组共 225,000 包计算。模拟回程入口计数为 original_at_b，缺口包括 FEC 编号前的损失和模拟 B 接收端本机损失。客户端套接字的丢包计数可能包含校验和重发包，不能直接加到缺失业务包数中。

| 调整位置 | 平均有效 Mbps | 到 B 前缺失 | 最终缺包 | P95 ms | 100 ms 内到达 |
|---|---:|---:|---:|---:|---:|
| 默认 | 99.89 | 30.36% | 32.89% | 132.8 | 62.00% |
| Xray | 103.16 | 26.24% | 30.63% | 128.1 | 60.42% |
| xtund | 103.96 | 21.14% | 29.22% | 174.4 | 53.22% |
| Xray 和 xtund | 127.09 | 5.60% | 14.27% | 198.1 | 75.05% |
| 再加客户端 | 118.00 | 17.55% | 19.54% | 193.1 | 52.07% |

同时增加服务端两处接收缓冲在本轮表现最好，但尾延迟变长。三轮中客户端套接字累计丢包从 21296 增至 41645，说明接收侧仍需优化。三处都增大后，客户端套接字丢包减少，但到 B 前缺失增加。同机竞争和短时波动使单项归因受限。本轮没有修改生产参数，也没有验证真机或服务器。
