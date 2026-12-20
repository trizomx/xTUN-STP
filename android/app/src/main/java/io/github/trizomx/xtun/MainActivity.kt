package io.github.trizomx.xtun

import android.app.Activity
import android.content.Intent
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.net.VpnService
import android.os.Bundle
import android.widget.*
import org.json.JSONObject

class MainActivity : Activity() {
    private val ink = 0xff12333c.toInt()
    private val muted = 0xff50696f.toInt()
    private val teal = 0xff00665d.toInt()
    private val paper = 0xfff1f6f5.toInt()
    private val inspector by lazy { Inspector(applicationContext) }
    private lateinit var network: TextView
    private lateinit var message: TextView
    private lateinit var rows: LinearLayout
    private fun dp(v: Int) = (v * resources.displayMetrics.density).toInt()
    private fun shape(c: Int) = GradientDrawable().apply {
        setColor(c)
        cornerRadius = dp(18).toFloat()
    }

    private fun LinearLayout.label(value: String, size: Int, color: Int = ink, bold: Boolean = false) =
        TextView(this@MainActivity).also {
            it.text = value
            it.textSize = size.toFloat()
            it.setTextColor(color)
            if (bold) it.setTypeface(Typeface.DEFAULT, Typeface.BOLD)
            it.setLineSpacing(dp(3).toFloat(), 1f)
            it.setPadding(0, dp(4), 0, dp(4))
            addView(it)
        }

    private fun LinearLayout.card(color: Int = 0xffffffff.toInt()) =
        LinearLayout(this@MainActivity).also {
            it.orientation = LinearLayout.VERTICAL
            it.background = shape(color)
            it.setPadding(dp(18), dp(14), dp(18), dp(14))
            addView(it, LinearLayout.LayoutParams(-1, -2).apply { topMargin = dp(14) })
        }

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        val page = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(22), dp(24), dp(22), dp(40))
        }
        val scroll = ScrollView(this).apply {
            setBackgroundColor(paper)
            addView(page)
            setOnApplyWindowInsetsListener { v, insets ->
                v.setPadding(insets.systemWindowInsetLeft, insets.systemWindowInsetTop,
                    insets.systemWindowInsetRight, insets.systemWindowInsetBottom)
                insets
            }
        }
        setContentView(scroll)
        with(page) {
            label("xtun", 32, ink, true)
            label("ANDROID    /    1.1     ·     Mihomo 1.19.35", 13, muted)
            with(card(ink)) {
                network = label("未连接", 22, -1, true)
                selected = label("请先导入订阅", 15, 0xff9fe6d7.toInt())
                connect = action("连接", true) {
                    if (TunnelService.active) {
                        startService(Intent(this@MainActivity,TunnelService::class.java).setAction(TunnelService.STOP))
                    } else {
                        val ask = VpnService.prepare(this@MainActivity)
                        if (ask != null) startActivityForResult(ask,2) else startTunnel()
                    }
                }
            }
            with(card()) {
                label("订阅",19,ink,true)
                label("内联 YAML · 最大 1 MiB · 加密保存在本机",13,muted)
                val bar = LinearLayout(this@MainActivity)
                addView(bar)
                edits += bar.action("选文件") {
                    startActivityForResult(Intent(Intent.ACTION_OPEN_DOCUMENT)
                        .addCategory(Intent.CATEGORY_OPENABLE).setType("*/*"),1)
                }
                edits += bar.action("订阅链接") {
                    val field = EditText(this@MainActivity).apply {
                        hint = "https://"
                        inputType = 0x91
                        importantForAutofill = android.view.View.IMPORTANT_FOR_AUTOFILL_NO
                    }
                    android.app.AlertDialog.Builder(this@MainActivity).setTitle("导入 HTTPS 订阅")
                        .setView(field).setPositiveButton("导入") { _,_ -> load(null,field.text.toString().trim()) }
                        .setNegativeButton("取消",null).show()
                }
                update = bar.action("更新") { load(null,profile!!.getString("URL")) }
                message = label("选择可信来源。连接期间请先断开再编辑。",14,muted)
                rollback = action("恢复上一份订阅") {
                    profile?.optJSONObject("Previous")?.let { save(it) }
                }
                edits += rollback
                clear = action("移除本机订阅") {
                    android.app.AlertDialog.Builder(this@MainActivity).setMessage("移除本机配置和订阅链接？")
                        .setPositiveButton("移除") { _,_ ->
                            Profile.clear(this@MainActivity)
                            profile = null
                            rows.removeAllViews()
                            message.text = "订阅已移除"
                            drawStatus()
                        }.setNegativeButton("取消",null).show()
                }
                edits += clear
            }
            rows = LinearLayout(this@MainActivity).apply { orientation = LinearLayout.VERTICAL }
            addView(rows)
        }
        profile = runCatching { Profile.read(this) }.getOrNull()
        profile?.let { render(it) }
        drawStatus()
    }

    private val edits = mutableListOf<Button>()
    private lateinit var selected: TextView
    private lateinit var update: Button
    private lateinit var clear: Button
    private lateinit var rollback: Button
    private lateinit var connect: Button
    private var profile: JSONObject? = null
    private var busy = false
    private fun LinearLayout.action(title: String,primary: Boolean = false,block: () -> Unit): Button {
        val btn = Button(this@MainActivity).apply {
            text = title
            setTextColor(if (primary) -1 else teal)
            background = shape(if (primary) teal else 0xffe8f4f1.toInt())
            setOnClickListener { block() }
        }
        val horizontal = orientation == LinearLayout.HORIZONTAL
        addView(btn,LinearLayout.LayoutParams(if (horizontal) 0 else -1,dp(50),if (horizontal) 1f else 0f)
            .apply { topMargin = dp(10); marginEnd = if (horizontal) dp(3) else 0 })
        return btn
    }
    private fun drawStatus() {
        val active = TunnelService.active
        network.text = TunnelService.status
        selected.text = profile?.optString("Node")?.ifEmpty { "按订阅规则" } ?: "请先导入订阅"
        connect.text = if (active) "断开" else "连接"
        connect.isEnabled = active || (profile != null && !busy)
        edits.forEach { it.isEnabled = !active && !busy }
        update.isEnabled = !active && !busy && !profile?.optString("URL").isNullOrBlank()
        rollback.visibility = if (profile?.has("Previous") == true) 0 else 8
        clear.visibility = if (profile == null) 8 else 0
    }
    private val poll = object: Runnable {
        override fun run() { drawStatus(); network.postDelayed(this,700) }
    }
    override fun onResume() { super.onResume(); poll.run() }
    override fun onPause() { network.removeCallbacks(poll); super.onPause() }

    private fun startTunnel() {
        if (android.os.Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) != android.content.pm.PackageManager.PERMISSION_GRANTED)
            requestPermissions(arrayOf(android.Manifest.permission.POST_NOTIFICATIONS),3)
        startForegroundService(Intent(this,TunnelService::class.java))
    }
    override fun onActivityResult(request: Int, code: Int, data: Intent?) {
        super.onActivityResult(request,code,data)
        if (code != RESULT_OK) return
        if (request == 2) startTunnel()
        if (request == 1) data?.data?.let { load(it,"") }
    }
    private fun load(uri: android.net.Uri?,url: String) {
        if (TunnelService.active || busy) return
        busy = true
        drawStatus()
        message.text = "正在读取和校验…"
        inspector.inspect(uri,url) { result ->
            runOnUiThread {
                if (isDestroyed || isFinishing) return@runOnUiThread
                busy = false
                val error = result.optString("Error")
                if (error.isNotEmpty()) message.text = error
                else {
                    val list = result.getJSONArray("Nodes")
                    val prior = profile?.optString("Node")
                    val keep = prior != null && ((prior == "" && result.optBoolean("Rules")) ||
                        (0 until list.length()).any { list.getJSONObject(it).getString("Name")==prior })
                    val chosen = if (keep) prior else list.getJSONObject(0).getString("Name")
                    profile?.let {
                        val previous = JSONObject(it.toString())
                        previous.remove("Previous")
                        result.put("Previous",previous)
                    }
                    save(result.put("Node",chosen))
                }
                drawStatus()
            }
        }
    }
    private fun save(value: JSONObject) {
        if (TunnelService.active || busy) return
        try {
            Profile.save(this,value)
            profile = value
            render(value)
            drawStatus()
        } catch (_: Exception) { message.text = "保存失败，请检查设备密钥库和存储空间" }
    }
    private fun render(report: JSONObject) {
        rows.removeAllViews()
        val nodes = report.getJSONArray("Nodes")
        message.text = "共 ${nodes.length()} 个节点 · 点选后在顶部连接"
        fun option(name: String, detail: String) {
            val chosen = report.getString("Node")==name
            with(rows.card(if (chosen) 0xffdaf3eb.toInt() else -1)) {
                label(if (chosen) "●  当前选择" else "○  选择",13,teal,true)
                label(name.ifEmpty { "按订阅规则" },18,ink,true)
                label(detail,14,muted)
                setOnClickListener {
                    if (!TunnelService.active && !busy) {
                        val copy = JSONObject(report.toString()).put("Node",name)
                        save(copy)
                        network.requestRectangleOnScreen(android.graphics.Rect(0,0,network.width,network.height))
                    }
                }
            }
        }
        if (report.optBoolean("Rules")) option("","沿用订阅策略组和规则，可能包含直连")
        for (i in 0 until nodes.length()) {
            val item = nodes.getJSONObject(i)
            val detail = buildString {
                append(item.getString("Type").uppercase())
                item.getString("Via").takeIf { it.isNotEmpty() }?.let { append(" · 经由 $it") }
                item.getString("Download").takeIf { it.isNotEmpty() }?.let {
                    append("\nUDP 下行 → $it")
                    append(if (item.getBoolean("Fallback")) " · 可回退" else " · 禁止回退")
                }
            }
            option(item.getString("Name"),detail)
        }
    }
    override fun onDestroy() { inspector.close(); super.onDestroy() }
}
