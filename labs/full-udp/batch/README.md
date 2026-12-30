# 双缓冲与 WG 批量接收

沿用[服务端双缓冲](../buffers/README.md)的 b110 组，在同一测试二进制里切换 1 和 32 包的接收上限。Xray 和 xtund 各申请 512 KiB 接收缓冲，客户端缓冲不变。使用真实 XHTTP、WG、FEC 和 ARQ。IPv6 回环，模拟上行 7 Mbps、回程 200 Mbps，每个方向额外 20 ms，反向绑定 150 ms。无人工丢包。两核共享，四对测试按 AB、BA、BA、AB 顺序。每轮发送 75,000 个 1250 字节 UDP 负载，目标 150 Mbps。仅修改实验构建。

取到首包后立即取已经排队的包，队列为空就返回。保留逐包解析和复制。两组均统计 WG 接收接口交付的帧数 frames、调用数 calls、最大批量 largest 和取首包时的队列深度估计 queue_sample_peak。实际平均批量为总帧数除以总调用数。队列数据仅在取包时采样，包含首包，不能代表连续观测的队列最大值。其余字段见[原始实验](../README.md)。

## 复现

从仓库根目录执行。依赖 Linux、Go 1.25.5、Python 3、Xray 25.9.10 和项目固定版本的 dist/mihomo.tgz。每组输出独立日志至 LAB，测试结束后仅保留统计结果即可。

```sh
export LAB=$(mktemp -d)
export REAL_XRAY=/absolute/path/to/xray
bash labs/full-udp/buffers/prepare.sh
python3 labs/full-udp/batch/overlay.py "$LAB/core" "$LAB"
gofmt -w "$LAB/bind.go" "$LAB/xtun_loop_test.go"
(cd "$LAB/core" && go test -overlay="$LAB/batch.json" -vet=off -tags with_gvisor -mod=readonly -c -o "$LAB/batch" ./adapter)
cd labs/full-udp/batch
bash run.sh > "$LAB/results.csv"
python3 summarize.py "$LAB/results.csv"
```

## 本机结果

[八轮记录](results.csv) 每档共发送 300,000 包，以下吞吐取四轮均值，缺包率与 100 ms 内到达比例汇总全部发送包，P95 取四轮单程 P95 的中位数。

| 上限 | 实际每批 | 有效 Mbps | 最终缺包 | P95 ms | 100 ms 内到达 |
|---|---:|---:|---:|---:|---:|
| 1 | 1.00 | 138.51 | 5.709% | 135.75 | 76.92% |
| 32 | 6.83 | 146.63 | 0.678% | 111.55 | 73.00% |

批量模式四对吞吐均较高。第二对 P95 从 115.90 升至 229.99 ms，第四对批量模式也只有 34904 包在 100 ms 内到达。批量组在进入模拟 B 前的缺口从 6855 降至 283，客户端套接字丢包累计从 22646 降至 8032。两端共用两核，发送侧变化可能与本机调度有关，无法将全部收益归因于接收算法。未覆盖 Android、实际公网及内层 TCP。
