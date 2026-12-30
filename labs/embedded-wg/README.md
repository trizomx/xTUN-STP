# P3 · xtund 进程内 WG 原型

仅供 Linux 回环实验，禁止部署到公网。保留既有客户端和上行认证、UDP 绑定、FEC、ARQ、回程包格式。build.sh 在临时目录复制 xtund 的源码，仅把 UDP 模式的本地 WG 套接字替换为进程内接口，并限制监听地址。Go 依赖版本沿用 wg-batch 与仓库根模块。

- external 组使用 Xray XHTTP + WG 入站，经本地 UDP 与 xtund 交接。Xray 和 xtund 各申请 512 KiB 接收缓冲。
- internal 组的 Xray 只加载本机 XHTTP。xtund 读取测试自动生成的临时 WG 身份，每个测试会话创建 wireguard-go 设备和 mipstack。客户端发来的 WG 包通过有界队列交给设备。设备生成的密文经另一条 512 包队列交给原编码循环。WG 接口不启动本机 UDP 监听。测试源与服务端之间仍使用真实 UDP，申请 512 KiB 接收缓冲。
- 仅支持一次预热和单个固定本地 UDP 数据源。未实现通用目标转发、DNS、生产身份加载、多用户管理及重连。未替换正式版的 3x-ui WG、XHTTP 回程或 APK。两组的服务端 IP 栈、调度及队列均不同，不能把差值全部归因于少一次回环。

## 复现

使用 [P0 工具链](../full-udp/batch/README.md)。在项目根目录执行。需预先下载固定 Mihomo 源码包和 Xray 25.9.10。

```sh
export LAB=$(mktemp -d)
export REAL_XRAY=/absolute/path/to/xray
bash labs/full-udp/buffers/prepare.sh
python3 labs/full-udp/batch/overlay.py "$LAB/core" "$LAB"
gofmt -w "$LAB/bind.go" "$LAB/xtun_loop_test.go"
(cd "$LAB/core" && go test -overlay="$LAB/batch.json" -vet=off -tags with_gvisor -mod=readonly -c -o "$LAB/batch" ./adapter)
bash labs/embedded-wg/build.sh
bash labs/embedded-wg/run.sh > "$LAB/results.csv"
```

[逐轮结果](results.csv) 按 AB、BA、AB、BA 运行。使用同一批量上限 32 的客户端。输入 150 Mbps、上行 7 Mbps、回程 200 Mbps，无人工丢包。每轮 75,000 个 1250 字节业务包。两个方向各模拟 20 ms，绑定请求方向 150 ms。Linux 两核配额，所有进程共享。运行 python3 labs/embedded-wg/summarize.py 汇总存档数据。source_socket_drops 是测试源对端的内核 UDP 丢包，内置组 xtund_wg_drops 为 -1 表示不存在该套接字。进入模拟 B 前的缺口扣除已知套接字丢包后，只能标为未定位，不能直接计为进程内队列丢弃。

## 首轮对照

| 路径 | 平均有效 Mbps | 合计缺包率 | 单程 P95 中位数 | 100 ms 内送达 |
|---|---:|---:|---:|---:|
| 外置 WG | 107.61 | 25.89% | 228.19 ms | 43.89% |
| 内置 WG | 134.25 | 9.97% | 146.25 ms | 71.61% |

内置组四对中三对吞吐较高。第一轮内置组 P95 为 493.78 ms。内置组有 10570 包在回程入口前未能由现有套接字计数解释，其中 8264 包来自第一轮。外置第二轮低至 70.49 Mbps，此前 P0 外置四轮均值 146.63 Mbps。不能认定内置方案稳定优于外置。下一步分别计量服务端 UDP 注入、mipstack 读出、WG 输出和编码器接收，检查队列驻留和退出时的残留。
