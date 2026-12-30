package io.github.trizomx.xtun

import android.app.*
import android.content.Intent
import android.net.*
import android.os.*
import org.json.JSONObject
import java.io.File
import java.util.UUID
import java.util.concurrent.Executors

class TunnelService : VpnService() {
    companion object {
        @Volatile var active = false
        @Volatile var status = "未连接"
        @Volatile var quality = ""
        @Volatile var report: Pair<String,String>? = null
        @Volatile var updated = 0L
        const val STOP = "xtun.stop"
    }

    private var diagnostics = Diagnostics()
    private val handler = Handler(Looper.getMainLooper())
    private val ioPool = Executors.newCachedThreadPool()
    private val cm by lazy { getSystemService(ConnectivityManager::class.java) }
    private var tun: ParcelFileDescriptor? = null
    private var child: java.lang.Process? = null
    private var server: LocalServerSocket? = null
    private var generation = 0
    private var signature = ""
    private var failures = 0
    private var registered = false
    private val changed = Runnable { refresh() }
    private val callback = object : ConnectivityManager.NetworkCallback() {
        private fun update() {
            handler.removeCallbacks(changed)
            handler.postDelayed(changed, 700)
        }
        override fun onAvailable(network: Network) = update()
        override fun onLost(network: Network) = update()
        override fun onLinkPropertiesChanged(network: Network, lp: LinkProperties) = update()
    }

    private fun display(text: String) {
        status = text
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel("vpn","VPN",NotificationManager.IMPORTANCE_LOW))
        val stop = PendingIntent.getService(this,1,Intent(this,TunnelService::class.java).setAction(STOP),PendingIntent.FLAG_IMMUTABLE)
        val open = PendingIntent.getActivity(this,0,Intent(this,MainActivity::class.java),PendingIntent.FLAG_IMMUTABLE)
        val note = Notification.Builder(this,"vpn").setContentTitle("xTUN").setContentText(text)
            .setContentIntent(open).setOngoing(true).setOnlyAlertOnce(true)
            .setSmallIcon(android.R.drawable.stat_sys_upload)
            .addAction(Notification.Action.Builder(null,"断开",stop).build()).build()
        startForeground(41,note)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, id: Int): Int {
        if (intent?.action == STOP) {
            finishSession("已断开")
            return START_NOT_STICKY
        }
        if (active) return START_NOT_STICKY
        active = true
        signature = ""
        try {
            display("正在启动…")
            tun = requireNotNull(Builder().setSession("xTUN").setMtu(1360)
                .addAddress("198.18.0.1",30).addAddress("fdfe:dcba:9876::1",126)
                .addRoute("0.0.0.0",0).addRoute("::",0).addDnsServer("198.18.0.2")
                .addDisallowedApplication(packageName).establish())
            cm.registerDefaultNetworkCallback(callback,handler)
            registered = true
            refresh()
        } catch (_: Exception) { finishSession("无法建立 VPN，请检查系统授权") }
        return START_NOT_STICKY
    }

    private fun refresh() {
        if (!active) return
        val net = cm.activeNetwork
        val lp = net?.let { cm.getLinkProperties(it) }
        val key = "$net/${lp?.interfaceName}/${lp?.linkAddresses?.map { it.address.hostAddress }?.sortedBy { it }}"
        if (signature == key) return
        signature = key
        cancelCore()
        failures = 0
        if (net == null || lp == null) { display("等待网络恢复…"); return }
        setUnderlyingNetworks(arrayOf(net))
        launchCore()
    }

    private fun cancelCore() {
        diagnostics = Diagnostics()
        updated = 0L
        quality = ""
        generation++
        child?.destroyForcibly()
        child = null
        runCatching { server?.close() }
        server = null
    }

    // Aggregate rates from packet counts, not an average of unequal sample percentages.
    private class Metrics {
        var total = 0L
        var lost = 0L
        var residual = 0L
        var repaired = 0L
        var requests = 0L
        var retried = 0L
        var hybrid = 0L
        var deferred = 0L
        var received = 0L
        var parity = 0L
        var reordered = 0L
        var probes = 0
        fun percent(n: Long, d: Long) = if (d==0L) "—" else
            String.format(java.util.Locale.ROOT,"%.2f%%",100.0*n/d)
        fun update(line: String): String {
            val pieces = line.split(" ",limit=3)
            val s = JSONObject(pieces[2])
            total += s.getLong("Total")
            lost += s.getLong("Lost")
            residual += s.getLong("Residual")
            repaired += s.getLong("Recovered")
            requests += s.getLong("Requests")
            retried += s.getLong("Retransmitted")
            hybrid += s.optLong("Hybrid")
            deferred += s.optLong("Deferred")
            received += s.getLong("DataBytes")
            parity += s.getLong("ParityBytes")
            reordered += s.getLong("Reordered")
            val state = when (pieces[1]) { "fixed" -> "固定"; "auto" -> "自动"; else -> "关闭" }
            val k = s.getInt("K")
            val m = s.getInt("M")
            val ratio = if (m>0) " · 目标 $k+$m" else if (state=="自动") " · 暂无冗余" else ""
            val jitter = if (probes>=2) "${s.getLong("Jitter")} ms" else "—"
            val arq = if (s.optBoolean("ARQ")) "ARQ 补回 $retried 包  ·  请求 $requests 次" else "ARQ 已关闭"
            return "FEC $state$ratio  ·  本次连接\n" +
                "原始丢包 ${percent(lost,total)}  →  剩余 ${percent(residual,total)}\n" +
                "FEC 恢复 $repaired 包  ·  接收冗余 ${percent(parity,received)}\n" +
                "$arq\n" +
                (if (s.optBoolean("ARQ")) "混合恢复 ${hybrid} 包  ·  暂缓请求 ${deferred} 次\n" else "") +
                "乱序 $reordered 包  ·  RTT 波动 $jitter"
        }
    }

    private fun diagnosis(code: String): String {
        val stage = when (code.substringBefore('_')) {
            "TARGET" -> "中转地址格式错误"
            "DIAL" -> "上行代理拨号失败"
            "TLS" -> "中转 TLS 握手失败"
            "HELLO" -> "中转认证请求发送失败"
            "SESSION" -> "未收到有效中转会话"
            "CONFIRM" -> "UDP 绑定确认发送失败"
            "XHTTP" -> "XHTTP 回程未建立，请检查入站、转发与认证"
            "READY" -> "中转未确认就绪"
            "WGSTART" -> "WG 初始化失败"
            "RESOLVE" -> "下行地址解析失败"
            "STREAM" -> "WG 握手期间上行中断"
            "AUTH" -> "证书、指纹或令牌错误"
            "WG" -> "WG 握手超时"
            "UDP" -> "UDP 绑定失败"
            else -> "连接失败"
        }
        return "$stage [$code]"
    }

    private fun retry(reason: String = "连接中断") {
        cancelCore()
        val stamp = generation
        val seconds = 1 shl minOf(5, failures++)
        display("$reason · ${seconds} 秒后重连")
        handler.postDelayed({ if (active && generation == stamp) launchCore() },seconds * 1000L)
    }

    private fun launchCore() {
        val fd = tun ?: return
        val stamp = ++generation
        display(if (failures == 0) "正在启动…" else "正在恢复连接…")
        val name = "xtun-" + UUID.randomUUID()
        val local: LocalServerSocket
        val proc: java.lang.Process
        try {
            local = LocalServerSocket(name)
            server = local
            proc = ProcessBuilder(File(applicationInfo.nativeLibraryDir,"libxtun.so").path,"vpn")
                .directory(GeoData.home(this).apply { mkdirs() }).redirectError(File("/dev/null")).start()
            child = proc
        } catch (_: Exception) { finishSession("内核启动失败"); return }
        var ready = false
        var mode = ""
        var metrics = Metrics()
        handler.postDelayed({ if (generation == stamp && !ready) retry() },55000)
        ioPool.execute {
            try {
                try { GeoData.prepare(this) } catch (_: Exception) {
                    handler.post { if (generation == stamp) finishSession("地理数据库校验失败，请检查空间或重新安装") }
                    return@execute
                }
                val profile = Profile.read(this)
                val builtin = profile.optBoolean("Builtin") || !profile.optBoolean("Rules")
                val route = profile.optString("Mode","rule")
                val req = JSONObject().put("Config",profile.getString("Config"))
                    .put("Mode",if (route=="rule" && profile.optBoolean("Builtin")) "builtin" else route)
                    .put("Choices",profile.optJSONObject(if (builtin) "BuiltinChoices" else "Choices") ?: JSONObject())
                    .put("Node",profile.getString("Node")).put("Socket",name)
                proc.outputStream.write((req.toString()+"\n").toByteArray())
                proc.outputStream.flush()
                local.accept().use { socket ->
                    require(socket.peerCredentials.uid == android.os.Process.myUid())
                    socket.setFileDescriptorsForSend(arrayOf(fd.fileDescriptor))
                    socket.outputStream.write(1)
                }
                local.close()
                proc.inputStream.bufferedReader().useLines { lines ->
                    lines.forEach { line ->
                        handler.post {
                            if (generation != stamp) return@post
                            when {
                                line.startsWith("DIAG ") -> {
                                    if (line.length < 4096) runCatching {
                                        report = diagnostics.sample(line.substring(5))
                                        updated = SystemClock.elapsedRealtime()
                                    }
                                }
                                line.startsWith("FEC ") -> {
                                    if (mode.startsWith("已连接")) quality = metrics.update(line)
                                }
                                line == "FAIL AUTH" -> {
                                    cancelCore()
                                    display("证书、指纹或令牌错误 · 流量已暂停，请断开并检查配置")
                                }
                                line == "FAIL WG" -> retry("WireGuard 握手超时")
                                line == "FAIL UDP" -> retry("UDP 下行不可用")
                                line.startsWith("FAIL ") -> retry(diagnosis(line.removePrefix("FAIL ")))
                                line == "EMPTY" -> finishSession("规则集为空，请检查订阅和网络")
                                line == "INVALID" -> finishSession("配置无效，请检查节点、DNS 和规则")
                                line == "READY" -> {
                                    ready = true
                                    failures = 0
                                    display(mode.ifEmpty { "VPN 已启动" })
                                }
                                line.startsWith("STATE ") -> {
                                    val parts = line.split(" ")
                                    val failure = parts.getOrNull(1)?.takeIf { it.startsWith("ERROR_") }
                                    if (failure != null) {
                                        mode = diagnosis(failure.removePrefix("ERROR_"))
                                        if (req.getString("Node").isNotEmpty()) retry(mode) else display(mode)
                                        return@post
                                    }
                                    val rtt = parts.getOrNull(2)?.toLongOrNull() ?: -1
                                    if (rtt<0) { quality = ""; metrics = Metrics(); diagnostics = Diagnostics(); updated = 0L } else metrics.probes++
                                    val state = parts.getOrNull(1).orEmpty()
                                    mode = if (state.matches(Regex("XHTTP[46]_[0-6]"))) {
                                        val live = state.last()
                                        val route = "XHTTP"
                                        if (live == '0') "$route 回程重连中 · 0/6"
                                        else "已连接 · IPv${state.substringBefore('_').last()} $route $live/6" +
                                            if (rtt >= 0) " · $rtt ms" else ""
                                    } else when (state) {
                                        "UDP4","UDP6" -> "已连接 · IPv${parts[1].last()} UDP" +
                                            if (rtt >= 0) " · $rtt ms" else ""
                                        "FALLBACK" -> "已回退 · 原代理双向传输"
                                        "RETRY" -> "下行中断 · 正在重建…"
                                        "ERROR" -> "下行重建失败"
                                        else -> "正在连接…"
                                    }
                                    if (ready) display(mode)
                                    if (parts.getOrNull(1) == "ERROR" && req.getString("Node").isNotEmpty()) retry()
                                }
                            }
                        }
                    }
                }
            } catch (_: Exception) {
                // Errors are reported without configuration data.
            } finally {
                handler.post { if (generation == stamp && active) retry() }
            }
        }
    }

    private fun finishSession(message: String) {
        active = false
        status = message
        handler.removeCallbacksAndMessages(null)
        if (registered) runCatching { cm.unregisterNetworkCallback(callback) }
        registered = false
        cancelCore()
        tun?.close()
        tun = null
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }
    override fun onRevoke() { handler.post { finishSession("VPN 授权已撤销") } }
    override fun onDestroy() {
        if (active) finishSession("已停止")
        ioPool.shutdownNow()
        super.onDestroy()
    }
}
