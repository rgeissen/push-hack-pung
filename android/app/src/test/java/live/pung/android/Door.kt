package live.pung.android

import live.pung.android.rack.each
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/** the app's Pung in the stand-in's container (android/door.c, `bash android/standin.sh door`), asked as the app asks it in its own process */
class Door(private val at: String = System.getProperty("pung.door") ?: "http://127.0.0.1:7870") : PungDoor {
    override fun open(method: String, target: String, body: ByteArray?): Answer? = runCatching {
        val c = URL(at + target).openConnection() as HttpURLConnection
        c.requestMethod = method; c.connectTimeout = 3000; c.readTimeout = 60_000
        if (body != null) { c.doOutput = true; c.outputStream.use { it.write(body) } }
        val code = c.responseCode
        val s = (if (code < 400) c.inputStream else c.errorStream) ?: "".byteInputStream()
        object : Answer {
            override val code = code
            override val type = c.contentType ?: ""
            override fun read(buf: ByteArray, off: Int, len: Int) = s.read(buf, off, len)
            override fun end() { runCatching { s.close(); c.disconnect() } }
        }
    }.getOrNull()

    companion object {
        fun ask(method: String, path: String, vararg f: Pair<String, Any?>): JSONObject {
            val r = Pung.call(method, path, if (f.isEmpty()) null else JSONObject(f.toMap()).toString().toByteArray())
            check(r.ok) { "$method $path: ${r.code} ${r.text}" }
            return runCatching { r.json }.getOrDefault(JSONObject())
        }
        fun chains() = ask("GET", "/api/rack").optJSONArray("chains").each { it }
        fun clear() { chains().forEach { ask("DELETE", "/api/rack/chains/${it.getInt("id")}") } }

        /** a chain as a player makes one */
        fun chain(name: String, vararg devices: Pair<String, String>, set: Map<String, Any> = emptyMap()): Int {
            val before = chains().map { it.getInt("id") }.toSet()
            ask("POST", "/api/rack/chains", "name" to name)
            val id = chains().map { it.getInt("id") }.first { it !in before }
            for ((m, k) in devices) ask("POST", "/api/rack/chains/$id/devices", "module" to m, "kind" to k)
            ask("POST", "/api/rack/chains/$id", *(mapOf<String, Any>("name" to name) + set).toList().toTypedArray())
            return id
        }
    }
}
