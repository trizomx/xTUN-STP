# Tsubasa 数据报分离实验

本地研究分支 research/tsubasa-split。通过独立 Go module 使用 [上游完整模块](https://github.com/AFK-in-RL/tsubasa/tree/0fcb1e03fa8871aedeba6797a397129bd3f711ff) 的 relay 客户端和服务端，保留上游握手、反馈、FEC、HARQ 和重排。开启 Measure，未开启实验性 CC。上游源码无补丁。依赖见 go.mod 和 go.sum，授权见 TSUBASA-LICENSE 与 TSUBASA-NOTICE，仅限许可范围内的非商业研究。未把依赖引入正式 Mihomo 或 APK，分发前需解决 GPL 与非商业限制的许可问题。

## 如何分离

- 每个会话使用一组独立的回环端口。客户端将所有发往本地 front 的上游数据报交给 Upload，经 xTUN 帧送往模拟 A。C 的 Inject 从 back 端口向本地 Tsubasa 服务端注入，服务端连接测试后端。握手请求、报告和修复请求都经 A。
- ReturnReader 仅接收本会话服务端的回包，经模拟 B 从 front 交回客户端。无 B 反向数据通道。真实网络仍要做 UDP 绑定与保活。
- 实验中每轮使用随机共享密钥，front 只在受控回环中记住首个源地址。生产需要认证上行、验证绑定、按会话派生密钥、保护本地端口并处理重连。未接入真实 XHTTP、WG、Android、端口转发或公网。不要直接部署。

## 复现

进入 labs/tsubasa 后使用 Go 1.27.5。更新时将下方最后一行的提交替换为经核对的上游提交，复核许可、依赖和配置默认值，执行 go mod tidy 后重跑对照。

```sh
go mod verify
go test -c -o /tmp/xtun-split.test
GOMAXPROCS=2 /tmp/xtun-split.test -test.v
GOMAXPROCS=2 /tmp/xtun-split.test -test.v -test.run='TestSplit/xtun-0'
# go get github.com/AFK-in-RL/tsubasa/relay@0fcb1e03fa8871aedeba6797a397129bd3f711ff
```

## 指标

Linux 两核配额，IPv6 回环，A 为有序字节流 7 Mbps，B 为 UDP 200 Mbps，单向各加 20 ms。仅 B 在出队前按固定种子对外层包独立随机丢弃。raw 是同一模拟线路的无纠错回程基线，仍有公共的上行分帧。xtun 直接使用仓库 internal/link 自动 RS、ARQ、2 秒反馈，模拟控制帧，RTT 固定 40 ms。tsu 使用上游 relay 默认自适应参数。各组统一申请 2 MiB UDP 接收缓冲区，内部自建套接字沿用上游设置。

握手后先做 15 次 64 字节往返探测，超时 250 ms，仅统计匹配响应。随后以 150 Mbps 发送 75000 个 1200 字节带序号的模拟包，持续 4.8 秒，最晚在 6 秒截止。有效吞吐按去重字节除以 4.8 秒与最后交付时间的较大值。负载延迟为收到的包从后端写入到客户端读出的单程时间。流量倍数包含 B 上所有数据、修复和控制包及每包 48 字节 IPv6/UDP 头，除以交付业务字节。上行只统计负载阶段的帧字节，忽略真实 XHTTP/TLS 开销。

[原始结果](results.csv) 中 1% 丢包时两种实现都收齐业务包，xTUN 149.17 Mbps，Tsubasa 149.14 Mbps，流量倍数分别 1.170 和 1.208。零注入下 xTUN 首轮少 1290 包，单独复测收齐，未定位缺失位置。单轮受调度、队列和本机丢包影响。该负载无法比较吞吐上限，也不代表手机实际网速。正式版保持原实现。

## 3% 至 15% 回程随机丢包

[逐轮数据](high-loss.csv) 沿用上述条件。xTUN 和 Tsubasa 各档依次运行三个种子，裸回程仅运行 712 作参考。以下每列独立取三轮中位数。缺失率按截止时仍未交付的业务包计算，包含可能的本机掉包和超时。100 ms 内到达比例以全部 75000 包为分母，P95 仅统计交付包。

| 丢包 | 方案 | 有效 Mbps | 缺失 % | 下行 P95 ms | 小于 100 ms % | 流量倍数 | 上行 Mbps |
|---|---|---|---|---|---|---|---|
| 3% | xtun | 147.780 | 0.000 | 67.380 | 99.891 | 1.248 | 0.009 |
| 3% | tsu | 148.560 | 0.000 | 82.940 | 99.891 | 1.256 | 0.032 |
| 5% | xtun | 141.300 | 0.989 | 205.570 | 32.020 | 1.333 | 0.017 |
| 5% | tsu | 140.560 | 0.000 | 346.280 | 34.531 | 1.330 | 0.041 |
| 10% | xtun | 145.610 | 0.228 | 172.990 | 48.904 | 1.332 | 0.091 |
| 10% | tsu | 132.040 | 1.083 | 542.700 | 26.076 | 1.460 | 0.056 |
| 15% | xtun | 142.900 | 3.428 | 245.850 | 55.557 | 1.347 | 0.231 |
| 15% | tsu | 117.690 | 11.751 | 587.410 | 18.821 | 1.647 | 0.136 |

5% 下 Tsubasa 两次收齐，另一次缺 872 包。15% 下两者均出现明显排队，Tsubasa 每交付一字节的回程用量更高。按 150 Mbps 输入与 200 Mbps 回程估算，持续满额交付允许的流量倍数约为 1.33。该比值亦受未交付数据影响，不能单独归因于纠错冗余。实验未开启 Tsubasa 的可选 CC，未测突发丢包。

使用前文编译命令后执行以下命令。ROW 与 ONTIME 分别给出原有指标及 100 ms 内送达的数量。采集时允许有交付的低成功率轮次输出，全部样本满足原测试门槛，存档代码保留原门槛。

```sh
export GOMAXPROCS=2
/tmp/xtun-split.test -test.v -test.run='^TestSplit$/^(raw|xtun|tsu)-(3|5|10|15)$' -loss-seed=712
for seed in 713 714; do
  /tmp/xtun-split.test -test.v -test.run='^TestSplit$/^(xtun|tsu)-(3|5|10|15)$' -loss-seed="$seed"
done
```
