package io.github.trizomx.xtun

import android.app.Activity
import android.net.ConnectivityManager
import android.os.Bundle
import android.widget.TextView
import java.net.Inet4Address
import java.net.Inet6Address

class MainActivity : Activity() {
    private lateinit var status: TextView

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        status = TextView(this).apply {
            setPadding(56, 112, 56, 56)
            textSize = 18f
            setTextColor(0xff13384c.toInt())
            setBackgroundColor(0xfff2f8fa.toInt())
            setLineSpacing(8f, 1.1f)
            setOnClickListener { refresh() }
        }
        setContentView(status)
    }

    override fun onResume() {
        super.onResume()
        refresh()
    }

    private fun refresh() {
        val cm = getSystemService(ConnectivityManager::class.java) ?: return
        val ips = cm.activeNetwork?.let { cm.getLinkProperties(it) }
            ?.linkAddresses.orEmpty().map { it.address }.filterNot { it.isLinkLocalAddress }
        fun label(found: Boolean) = if (found) "已检测到" else "未检测到"
        status.text = """
            xtun   /   网络预检

            当前默认网络
            IPv4 地址    ${label(ips.any { it is Inet4Address })}
            IPv6 地址    ${label(ips.any { it is Inet6Address })}

            点击刷新

            仅检查本机地址。尚未测试公网连通性或启动 VPN。
        """.trimIndent()
    }
}
