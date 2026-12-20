package io.github.trizomx.xtun

import android.content.Context
import java.io.File
import java.security.MessageDigest
import java.security.DigestInputStream

object GeoData {
    fun home(c: Context) = File(c.noBackupFilesDir,"mihomo")
    private fun hash(f: File): String {
        val digest = MessageDigest.getInstance("SHA-256")
        DigestInputStream(f.inputStream(),digest).use {
            val buffer = ByteArray(65536)
            while (it.read(buffer) >= 0) Unit
        }
        return digest.digest().joinToString("") { "%02x".format(it) }
    }
    @Synchronized fun prepare(c: Context) {
        for ((name,sha) in mapOf(
            "geoip.metadb" to "3c47dd4dfeeb81106b53dfc38bafda076a98c73a051ff1de8f23709021e08b37",
            "geosite.dat" to "9a8ec164b9b9f15636d2f8c10ebb3340d39e9d54dd2a541e368aa55fd76b12ca"
        )) {
            val target = File(home(c),name)
            if (target.isFile && hash(target)==sha) continue
            val part = File(home(c),"$name.part")
            c.assets.open("geo/$name").use { src -> part.outputStream().use { src.copyTo(it) } }
            check(hash(part)==sha && part.renameTo(target))
        }
    }
}
