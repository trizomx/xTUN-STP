package io.github.trizomx.xtun

import android.content.Context
import android.net.Uri
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.AtomicFile
import org.json.JSONObject
import java.io.File
import java.net.URL
import java.security.KeyStore
import java.util.Base64
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import javax.net.ssl.HttpsURLConnection

object Profile {
    private const val alias = "xtun-profile"
    private fun file(c: Context) = AtomicFile(File(c.noBackupFilesDir,"profile"))
    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        return store.getKey(alias,null) as? SecretKey ?:
            KeyGenerator.getInstance("AES","AndroidKeyStore").apply {
                init(KeyGenParameterSpec.Builder(alias,KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes("GCM").setEncryptionPaddings("NoPadding").build())
            }.generateKey()
    }
    @Synchronized fun save(c: Context, value: JSONObject) {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE,key())
        val data = cipher.iv + cipher.doFinal(value.toString().toByteArray())
        val f = file(c)
        val sink = f.startWrite()
        try { sink.write(data); f.finishWrite(sink) }
        catch (e: Exception) { f.failWrite(sink); throw e }
    }
    @Synchronized fun read(c: Context): JSONObject {
        val data = file(c).readFully()
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE,key(),GCMParameterSpec(128,data,0,12))
        return JSONObject(String(cipher.doFinal(data,12,data.size-12),Charsets.UTF_8))
    }
    @Synchronized fun clear(c: Context) { file(c).delete() }
}

class Inspector(private val context: Context) {
    private val worker = Executors.newSingleThreadExecutor()
    @Volatile private var process: Process? = null
    fun close() { worker.shutdownNow(); process?.destroyForcibly() }

    private fun bytes(uri: Uri?, url: String): ByteArray {
        var remote: HttpsURLConnection? = null
        try {
            val stream = if (uri != null) {
                require(uri.scheme == "content")
                requireNotNull(context.contentResolver.openInputStream(uri))
            } else {
                val address = URL(url)
                require(address.protocol == "https" && address.userInfo == null)
                val conn = address.openConnection() as HttpsURLConnection
                remote = conn
                conn.connectTimeout = 10000
                conn.readTimeout = 15000
                conn.instanceFollowRedirects = false
                require(conn.responseCode == 200)
                conn.inputStream
            }
            return stream.use {
                val data = ByteArray(1048577)
                var n = 0
                while (n < data.size) {
                    val len = it.read(data,n,data.size-n)
                    if (len < 0) break
                    n += len
                }
                require(n in 1..1048576)
                data.copyOf(n)
            }
        } finally { remote?.disconnect() }
    }

    fun inspect(uri: Uri?, url: String, deliver: (JSONObject) -> Unit) {
        worker.execute {
            val result = try {
                val data = bytes(uri,url)
                val child = ProcessBuilder(File(context.applicationInfo.nativeLibraryDir,"libxtun.so").path)
                    .directory(context.cacheDir).redirectError(File("/dev/null")).start()
                process = child
                val timer = Executors.newSingleThreadScheduledExecutor()
                try {
                    timer.schedule({ child.destroyForcibly() },15,TimeUnit.SECONDS)
                    child.outputStream.use { it.write(data) }
                    val text = child.inputStream.bufferedReader().use { it.readText() }
                    check(child.waitFor() == 0)
                    JSONObject(text).put("Config",Base64.getEncoder().encodeToString(data)).put("URL",url)
                } finally {
                    timer.shutdownNow()
                    child.destroyForcibly()
                    process = null
                }
            } catch (_: Exception) {
                JSONObject().put("Error","导入失败，请检查来源、文件大小和内核架构。")
            }
            if (!worker.isShutdown) deliver(result)
        }
    }
}
