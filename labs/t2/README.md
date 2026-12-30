# Android T2 · 上行与六路回程分开配置

在 1.6.1 客户端分支上增加独立的 return-proxy，包版本 1.6.1-T2，versionCode 13。配套服务器为 T1-SS，旧版客户端的 SS 上行仅可配 UDP 回程。旧订阅不写 return-proxy 时继续复用上行的 XHTTP 设置。旧 APK 不认识新字段，先更新 APK 再导入新订阅。

[配置说明](../../docs/yaml.md) · [回环脚本](loop.sh)

## 复现

先运行 bash scripts/check.sh 和 bash scripts/core.sh test，再运行 bash scripts/android.sh。若需单独复核链式拨号，按 scripts/core.sh 解包固定 Mihomo、复制扩展并应用 scripts/overlay.py。用 CORE 指向该目录，REAL_XRAY 指向 Xray，T1_SS_ROOT 指向本分支仓库根目录，Python 需有 asyncssh。脚本只使用本地测试入口及临时生成的凭据。

```sh
for mode in direct ssh old; do
  CASE=$mode bash labs/t2/loop.sh || exit 1
done
```

direct 和 ssh 分别测 SS 直连和 SSH → SS，old 测旧式 XHTTP 上下行。每组包含 IPv4 和 IPv6。独立回程测试故意让 WG 地址与实际回程入口不同，检查六路在线、五条 TCP 流每条 2 MiB 回显和 UDP 数据完整性。测试用目标映射只在临时中转程序里生效。公网路由、真实手机 TUN 和吞吐需另外验证。
