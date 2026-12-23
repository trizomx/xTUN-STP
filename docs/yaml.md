# 订阅兼容约定 · 草案 v1

[1.5 alpha2](v1.5-alpha2.md) 使用 transport: xhttp，移除旧 tcp 选项。原 UDP 订阅仍可导入。

[1.5 alpha1](v1.5.md) 在 xtun-opts 下支持 transport: tcp，固定六路，移除 fec、arq，关闭 fallback。缺省或 udp 沿用 1.4。

[1.4](v1.4.md) 支持 xtun-opts.arq 布尔开关。交付订阅保持 fallback 为 false，直到用户另行指定。

1.3 配置与迁移见 [FEC 参数说明](v1.3.md)。

1.1 自签模式新增 cert-sha256，需填写 C 的 64 位十六进制证书指纹，省略 server-name。参见[三机示例](../configs/selfsigned.example.yaml)。
[1.0 内部构建](v1.md) 支持在原代理节点添加以下字段，保留原有名称、类型、凭据和 dialer-proxy。见[混合订阅示例](../configs/xtun.example.yaml)。原版 Mihomo 不提供此扩展。

```yaml
xtun-opts:
  download-proxy: 香港-WG
  fallback: false
  arq: true
```

## 字段和路径

- relay-port 为中转 TCP 与 UDP 共用端口，默认 58800。普通 WG 的 port 不变。upload-server 可单独指定末跳到中转的地址，server-name 指定 TLS 校验证书名，两者均默认取 WG 的 server。token 为 32 至 256 字节的字符串，非回环监听必须设置。详见[部署说明](server.md)。

- `download-proxy` 必填，按名称引用唯一的 `type: wireguard` 节点。沿用该节点的端点、密钥、隧道地址、MTU 和保活设置。外层 UDP 可用 IPv4 或 IPv6，隧道内地址和 `allowed-ips` 不决定外层地址族。
- `fallback` 为布尔值，缺省关闭。显式开启时，下行不可用可让新连接通过原代理及其拨号链双向传输。不得改为直连，不保证存量连接无损迁移。配置错误或身份认证失败应报错。
- 原出站负责把业务上传和内层确认送至配套服务端。若 SS2022 节点设置 `dialer-proxy: SSH-中转`，上行顺序为客户端 → SSH → SS2022 → xtun 服务端。下行由服务端通过原生 WireGuard UDP 直回客户端。允许少量地址绑定和保活。
- 下行引用只提供会话参数。普通 WireGuard 服务端无法自行完成非对称传输。多个上行引用同一配置时须隔离会话，防止对端地址被另一条连接覆盖。

## 解析与更新

1. 节点不含 `xtun-opts` 时完整沿用上游行为，不增加校验、DNS 查询、测速或定时器。不得根据协议或节点名推断启用。单独选中普通 WG 节点仍沿用其原始行为。
2. 显式配置须为映射。引用缺失、重名、指向策略组或非 WG 节点、自引用及与拨号链形成的环路均须报告字段路径。允许前向引用，在节点表就绪后解析。仅首次实际使用时建立会话。
3. 测试内联节点和 proxy-providers 更新。先验证候选配置，再原子切换。失败保留上次有效配置。保留规则、DNS、TUN 和组成员语义，检查 `include-all`、`filter`、`exclude-filter` 和 `exclude-type` 是否意外选入下行节点。
4. 旧草案 `type: xtun` 不自动迁移。维护者须恢复真实上行类型和参数，将下行配置单列为 WG 节点，再添加引用。原版客户端应使用移除扩展字段且保留原代理链的普通订阅。
5. 示例中的地址和密钥都是占位符。使用临时测试密钥验证正向流程，禁止提交真实订阅和私钥。普通用户无需手动管理密钥。
