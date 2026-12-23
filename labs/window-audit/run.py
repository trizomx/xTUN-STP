import csv
import os
import pathlib
import re
import statistics
import subprocess as sp
import sys
import time

P = pathlib.Path
out = P(sys.argv[1]).resolve()


def bench(tag, flows, up, limit, age, buf=0):
    log = out / (tag + ".log")
    env = dict(
        os.environ,
        XTUN_TEST_RELAY=str(out / "server"),
        DELAY="20",
        FLOWS=str(flows),
        AUDIT_BUF=str(buf),
        AUDIT_LIMIT=str(limit),
        AUDIT_UP=str(up),
        AUDIT_AGE=str(age),
        AUDIT_LOG=str(log),
    )
    start = time.monotonic()
    output = out / (tag + ".txt")
    with output.open("w") as handle:
        proc = sp.Popen(
            [
                str(out / "client"),
                "-test.run=^TestXTunLoop$/IPv6",
                "-test.v",
                "-test.timeout=55s",
            ],
            env=env,
            stdout=handle,
            stderr=sp.STDOUT,
        )
    rss = 0
    drops = []
    while proc.poll() is None:
        try:
            parent = P("/proc") / str(proc.pid)
            ids = {
                child
                for f in parent.glob("task/*/children")
                for child in f.read_text().split()
            }
            port = P(str(log) + ".port")
            if port.exists():
                addr = port.read_text()
                for row in P("/proc/net/udp").read_text().splitlines()[1:]:
                    fields = row.split()
                    if fields[1] == addr and fields[2].startswith("0100007F:"):
                        drops.append((time.time_ns() // 1000000, int(fields[-1])))
            rss = max(
                rss,
                sum(
                    int(f.read_text().split()[1])
                    for f in [parent / "statm"]
                    + [P("/proc") / i / "statm" for i in ids]
                ),
            )
        except (OSError, IndexError):
            pass
        time.sleep(0.2)
    text = output.read_text()
    cpu = os.times()
    if proc.returncode or "RESULT" not in text:
        raise RuntimeError(text[-900:])
    d = dict(re.findall(r"(\w+)=(\S+)", text.split("RESULT ")[1].splitlines()[0]))
    rec = [list(map(int, r.split())) for r in log.read_text().splitlines()]
    rec = [r for r in rec if 0 <= r[0] - int(d["started"]) < 8000]
    assert len(rec) > 50
    a, b = rec[0], rec[-1]
    diff = lambda i: b[i] - a[i]
    assert drops
    measured = [v for ms, v in drops if 0 <= ms - int(d["started"]) < 8000]
    result = {
        "run": tag,
        "flows": flows,
        "capUp": up,
        "limit": limit,
        "age": age,
        "download": d["Mbps"],
        "upload": d["upMbps"],
        "idle": d["idle"],
        "loaded": d["loaded"],
        "p95": d["p95"],
        "cpu_pct": round(
            (cpu.children_user + cpu.children_system - prev[0])
            * 100
            / (time.monotonic() - start)
        ),
        "rss_MiB": round(rss * os.sysconf("SC_PAGE_SIZE") / 2**20),
        "pending_avg": round(statistics.mean(r[1] for r in rec)),
        "lane_peak": max(r[2] for r in rec),
        "out_peak": max(r[4] for r in rec),
        "data_peak": max(r[5] for r in rec),
        "blocked_pct": round(100 * diff(7) / diff(6), 2),
        "full_pct": round(100 * diff(8) / 6 / diff(6), 2),
        "aged_pct": round(100 * diff(9) / 6 / diff(6), 2),
        "out_full": diff(10),
        "repairs": diff(11),
        "buf": buf,
        "wg_drops": drops[-1][1],
        "wg_drops_sample": measured[-1] - measured[0],
    }
    prev[0] = cpu.children_user + cpu.children_system
    print(*result.values(), flush=True)
    dest = out / "results.csv"
    with dest.open("a") as f:
        w = csv.DictWriter(f, fieldnames=result)
        if not f.tell():
            w.writeheader()
        w.writerow(result)


prev = [0]
for i, item in enumerate(sys.argv[2:]):
    bench(str(time.time_ns()), *map(int, item.split(",")))
