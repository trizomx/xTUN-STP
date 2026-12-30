"""Extract a single peer locally. Never display source configuration."""
import base64
import json
import os
import sys

def normalize(value):
    b = base64.b64decode(value.rstrip("=") + "=", altchars=b"-_", validate=True)
    if len(b) != 32 or not any(b):
        raise ValueError()
    return base64.b64encode(b).decode()

try:
    with open(sys.argv[1], encoding="utf-8") as f:
        cfg = json.load(f)
    settings, = [i["settings"] for i in cfg["inbounds"]
                 if i.get("protocol") == "wireguard" and str(i.get("port")) == "45399"]
    peer, = [p for p in settings["peers"] if any(
        ip in ("10.0.0.2", "10.0.0.2/32") for ip in p.get("allowedIPs", []))]
    if any(v for k, v in peer.items() if k.lower() in ("presharedkey", "psk")):
        sys.exit("此测试包不支持 PSK，停止安装。")
    data = dict(secretKey=normalize(settings["secretKey"]), publicKey=normalize(peer["publicKey"]))
    with open(sys.argv[2], "x", opener=lambda p, f: os.open(p, f, 0o600)) as f:
        json.dump(data, f)
except (KeyError, ValueError, OSError, AttributeError, TypeError):
    sys.exit("导入失败。请检查 Xray 配置文件、45399 入站和唯一的 10.0.0.2/32 peer。")
