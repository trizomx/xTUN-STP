package io.github.trizomx.xtun

import org.json.JSONObject
import java.util.Locale

// Only numeric counters and a fixed family label leave this object.
internal class Diagnostics {
    private val rows = ArrayDeque<String>()
    private val probes = ArrayDeque<Long>()
    private var elapsed = 0L
    private var peak = 0.0
    private var total = 0L
    private var lost = 0L
    private var remaining = 0L
    private var drops = 0
    private val columns = listOf("MS","WG","Wire","FEC","Retry","Packets","Errors","Depth","Peak","P95us","Dequeued")
    private fun fmt(v: Double) = String.format(Locale.ROOT,"%.2f",v)
    private fun pct(n: Long,d: Long) = if (d>0) fmt(n*100.0/d)+"%" else "—"
    private fun rate(s: JSONObject,k: String) = s.getLong(k)*0.008/s.getLong("MS").coerceAtLeast(1)
    private fun queue(s: JSONObject): String {
        val us=s.getLong("P95us")
        val wait=when {
            us==0L -> "—"
            us>=524288L -> ">262 ms"
            us<10 -> "<0.01 ms"
            else -> "≤"+fmt(us/1000.0)+" ms"
        }
        return "${s.getLong("Depth")}/${s.getLong("Peak")} 包 · P95 $wait"
    }
    private fun overhead(s: JSONObject): String {
        val base=s.getLong("Wire")-s.getLong("FEC")-s.getLong("Retry")
        return pct(s.getLong("FEC"),base)+" / "+pct(s.getLong("Retry"),base)
    }
    private fun values(s: JSONObject?)=columns.joinToString(","){s?.getLong(it)?.toString().orEmpty()}

    fun sample(line: String): Pair<String,String> {
        val obj=JSONObject(line)
        val family=if(obj.getString("Family")=="UDP6") "IPv6 UDP" else "IPv4 UDP"
        val c=obj.getJSONObject("Client")
        val s=obj.optJSONObject("Server")
        val loss=obj.getJSONObject("Loss")
        val count=loss.getLong("Total")
        val raw=loss.getLong("Lost")
        val residual=loss.getLong("Residual")
        val burst=loss.getLong("Longest")
        val rtt=obj.getLong("RTT")
        val delivered=rate(c,"WG")
        elapsed+=c.getLong("MS")
        peak=maxOf(peak,delivered)
        total+=count
        lost+=raw
        remaining+=residual
        if(rtt>=0){
            probes.addLast(rtt)
            if(probes.size>120) probes.removeFirst()
        } else drops++
        val sorted=probes.sorted()
        fun quantile(p: Int) = if(sorted.isEmpty()) "—" else sorted[(sorted.size*p+99)/100-1].toString()
        val summary=buildString {
            appendLine("$family · 本窗 ${fmt(c.getLong("MS")/1000.0)} 秒")
            appendLine("手机接收 / 交付 WG  (Mbps)")
            appendLine("${fmt(rate(c,"Wire"))} / ${fmt(delivered)} · 峰值 ${fmt(peak)}")
            appendLine("本窗丢包  ${pct(raw,count)} → ${pct(residual,count)}")
            appendLine("累计丢包  ${pct(lost,total)} → ${pct(remaining,total)}")
            appendLine("最长连续缺失  $burst 包 · 结算 $count 包")
            appendLine("收端 FEC / 重传  ${overhead(c)}")
            appendLine("手机队列  ${queue(c)}")
            appendLine()
            if(s!=null) {
                appendLine("C 端 WG 输出 / UDP 发送  (Mbps)")
                appendLine("${fmt(rate(s,"WG"))} / ${fmt(rate(s,"Wire"))}")
                appendLine("发端 FEC / 重传  ${overhead(s)}")
                appendLine("C 端队列  ${queue(s)}")
                appendLine("本窗发送失败  ${s.getLong("Errors")} 次")
            } else appendLine(if(rtt<0) "本次探测超时" else "C 端暂无数据，请检查服务端版本")
            appendLine()
            appendLine("RTT P50 / P95 / P99  (ms)")
            appendLine("${quantile(50)} / ${quantile(95)} / ${quantile(99)} · ${sorted.size} 样本")
            append("探测超时 $drops 次 · 队列为当前/峰值")
        }
        rows.addLast("$elapsed,$rtt,$count,$raw,$residual,$burst,"+values(c)+","+values(s))
        if(rows.size>24) rows.removeFirst()
        val report=buildString {
            appendLine("xTUN 1.6.1-T2 · $family · 最近 ${rows.size} 窗")
            appendLine(summary)
            appendLine("C=手机 S=服务端，WG/Wire/FEC/Retry 为字节，P95us 为排队微秒桶，RTT -1 为超时")
            appendLine("elapsedMS,rttMS,total,lost,residual,longest,"+
                listOf("C","S").flatMap{prefix->columns.map{prefix+it}}.joinToString(","))
            append(rows.joinToString("\n"))
        }
        return summary to report
    }
}
