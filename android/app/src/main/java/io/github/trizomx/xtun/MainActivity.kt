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
    private lateinit var diagnosticView: TextView
    private lateinit var copyReport: Button
    private lateinit var quality: TextView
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
            label("xTUN", 32, ink, true)
            label("ANDROID    /    1.6.1-T2     ·     Mihomo 1.19.35", 13, muted)
            with(card(ink)) {
                network = label("未连接", 22, -1, true)
                selected = label("请先导入订阅", 15, 0xff9fe6d7.toInt())
                quality = label("",14,0xffc8f5eb.toInt())
                quality.visibility = 8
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
                var expanded = false
                val toggle = label("链路诊断    ＋",18,teal,true)
                toggle.setPadding(0,dp(10),0,dp(10))
                diagnosticView = label("",14,ink).apply { visibility=8 }
                copyReport = action("复制诊断报告") {
                    val result = TunnelService.report ?: return@action
                    val clipboard=getSystemService(android.content.ClipboardManager::class.java)
                    clipboard.setPrimaryClip(android.content.ClipData.newPlainText("xTUN 1.6.1-T2",result.second))
                    Toast.makeText(this@MainActivity,"已复制最近两分钟内的诊断数据",Toast.LENGTH_SHORT).show()
                }.apply { visibility=8 }
                toggle.setOnClickListener {
                    expanded = !expanded
                    toggle.text = if (expanded) "链路诊断    －" else "链路诊断    ＋"
                    diagnosticView.visibility=if(expanded) 0 else 8
                    copyReport.visibility=diagnosticView.visibility
                    drawStatus()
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
        val snapshot = TunnelService.report
        copyReport.isEnabled = snapshot!=null
        if (diagnosticView.visibility==0) {
            val stale=!active || TunnelService.updated==0L ||
                android.os.SystemClock.elapsedRealtime()-TunnelService.updated>12000
            val info = when {
                snapshot==null -> "选择 UDP 节点，连接约 5 秒后显示。"
                stale -> "上次采样 · 当前未更新\n"+snapshot.first
                else -> snapshot.first
            }
            if (diagnosticView.text!=info) diagnosticView.text=info
        }
        val metrics = TunnelService.quality
        quality.visibility = if (metrics.isEmpty()) 8 else 0
        if (quality.text != metrics) quality.text = metrics
        selected.text = profile?.let { p ->
            when (p.optString("Mode","rule")) {
                "direct" -> "直连"
                "global" -> "全局 · "+selectedNode(p)
                else -> if (p.optBoolean("Rules") && !p.optBoolean("Builtin"))
                    "规则 · "+(p.optJSONObject("Choices")?.optString("节点选择")?.takeIf { it.isNotBlank() }
                        ?: if (p.optJSONArray("Groups")?.optJSONObject(0)?.optString("Name")=="节点选择")
                            p.getJSONArray("Groups").getJSONObject(0).getString("Default") else "按订阅分流")
                    else "规则 · "+selectedNode(p)
            }
        } ?: "请先导入订阅"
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
                    val chosen = selectedNode(result.put("Node",profile?.optString("Node") ?: ""))
                    if (uri==null && url==profile?.optString("URL")) {
                        for (key in listOf("Mode","Choices","Builtin","BuiltinChoices"))
                            profile?.opt(key)?.let { result.put(key,it) }
                    }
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
    private val modes = linkedMapOf("rule" to "规则","global" to "全局","direct" to "直连")
    private fun visible(p: JSONObject): List<JSONObject> {
        val a = p.getJSONArray("Nodes")
        val nodes = (0 until a.length()).map { a.getJSONObject(it) }
        val hidden = nodes.flatMap { listOf(it.optString("Via"),it.optString("Download"),it.optString("Return")) }.toSet()
        return nodes.filterNot { it.getString("Name") in hidden }.ifEmpty { nodes }
    }
    private fun selectedNode(p: JSONObject): String {
        val names = visible(p).map { it.getString("Name") }
        return p.optString("Node").takeIf { it in names } ?: names.first()
    }
    private fun fallbackLabel(report: JSONObject, name: String): String {
        val nodes = report.getJSONArray("Nodes")
        var cursor = name
        repeat(nodes.length()) {
            val node = (0 until nodes.length()).firstOrNull { nodes.getJSONObject(it).optString("Name")==cursor }
                ?.let { nodes.getJSONObject(it) } ?: return ""
            if (node.optString("Download").isNotBlank())
                return if (node.optBoolean("Fallback")) "自动回退已开启" else "自动回退已关闭"
            cursor = node.optString("Via")
            if (cursor.isEmpty()) return ""
        }
        return ""
    }
    private fun render(report: JSONObject) {
        rows.removeAllViews()
        val nodes = visible(report)
        val mode = report.optString("Mode","rule")
        val sub = report.optBoolean("Rules") && !report.optBoolean("Builtin")
        val current = selectedNode(report)
        message.text = "共 ${nodes.size} 个节点 · 断开后可修改配置"
        fun change(key: String,value: Any) {
            if (TunnelService.active || busy) {
                Toast.makeText(this,"请先断开连接",Toast.LENGTH_SHORT).show()
                return
            }
            save(JSONObject(report.toString()).put(key,value))
        }
        with(rows.card()) {
            label("流量模式",19,ink,true)
            val bar = LinearLayout(this@MainActivity)
            addView(bar)
            modes.forEach { (id,title) -> bar.action(title,mode==id) { change("Mode",id) } }
            label("GeoIP  ·  GeoSite     离线库已内置",13,muted)
            when (mode) {
                "direct" -> label("所有流量直连",14,muted)
                "global" -> label("所有流量通过选中节点",14,muted)
                else -> {
                    val rules = report.optJSONArray(if (sub) "RuleList" else "BuiltinRules")
                    val count = if (sub) report.optInt("RuleCount") else rules?.length() ?: 0
                    val source = if (sub) "订阅规则" else "内置规则"
                    if (rules!=null) {
                        action("$source  ·  $count 条   ›") {
                            val list = Array(rules.length()) { i ->
                                "${i+1}    "+rules.getString(i).replace("XTUN-SELECTED",current)
                            }
                            android.app.AlertDialog.Builder(this@MainActivity)
                                .setTitle(if (count>list.size) "$source · 前 500 条" else source)
                                .setItems(list,null).setPositiveButton("关闭",null).show()
                        }
                    } else label("升级后请重新导入订阅以查看规则详情",14,muted)
                    if (report.optBoolean("Rules") && rules!=null)
                        action(if (sub) "改用内置规则" else "恢复订阅规则") { change("Builtin",sub) }
                    val groups = report.optJSONArray(if (sub) "Groups" else "BuiltinGroups")
                    if (groups!=null && groups.length()>0) label("策略组",17,ink,true)
                    for (i in 0 until (groups?.length() ?: 0)) {
                        val g = groups!!.getJSONObject(i)
                        val name = g.getString("Name")
                        val items = g.getJSONArray("Options")
                        val options = List(items.length()) { items.getString(it) }
                        val key = if (sub) "Choices" else "BuiltinChoices"
                        val choices = JSONObject(report.optJSONObject(key)?.toString() ?: "{}")
                        val value = choices.optString(name).takeIf { it in options } ?: g.getString("Default")
                        val labels = options.map { if (it=="XTUN-SELECTED") current else it }.toTypedArray()
                        val pos = options.indexOf(value)
                        action("$name   ·   ${labels[pos]}   ›") {
                            android.app.AlertDialog.Builder(this@MainActivity).setTitle(name)
                                .setSingleChoiceItems(labels,pos) { dialog,index ->
                                    dialog.dismiss()
                                    change(key,choices.put(name,options[index]))
                                }.setNegativeButton("取消",null).show()
                        }
                        if (sub && name=="节点选择") {
                            val hint = fallbackLabel(report,value)
                            if (hint.isNotEmpty()) label(hint,13,muted)
                        }
                    }
                    if (sub) {
                        label("分流出口由订阅规则和策略组决定",13,muted)
                        return
                    }
                }
            }
        }
        if (mode=="direct") return
        for (item in nodes) {
            val name = item.getString("Name")
            val chosen = current==name
            with(rows.card(if (chosen) 0xffdaf3eb.toInt() else -1)) {
                label(if (chosen) "●  当前选择" else "○  选择",13,teal,true)
                label(name,18,ink,true)
                label(item.getString("Type").uppercase() +
                    (if (item.optString("Return").isNotEmpty()) " · 六路 XHTTP" else "") +
                    (if (item.optString("Via").isNotEmpty()) " · 链式代理" else "") +
                    fallbackLabel(report,name).let { if (it.isEmpty()) "" else " · $it" },14,muted)
                setOnClickListener { change("Node",name) }
            }
        }
    }
    override fun onDestroy() { inspector.close(); super.onDestroy() }
}
