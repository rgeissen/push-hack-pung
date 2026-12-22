// Pung's page in the app, asked of Pung in this process with no port (the iPad's pung://, PungScheme.swift). The page is
// at https://pung.app.internal/, an address that exists in these web views alone: every request to it is answered here,
// and nothing else is ever loaded in them (a link out of Pung opens in the browser). What Android's web view cannot carry
// by itself goes through assets/bridge.js.
package live.pung.android

import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.util.Base64
import android.util.Log
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.webkit.JavaScriptReplyProxy
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import org.json.JSONObject
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors

const val PUNG_ORIGIN = "https://pung.app.internal"

/** waits for Pung to be up (a moment after the process starts), then asks */
internal fun openWaiting(method: String, target: String, body: ByteArray?, gone: () -> Boolean = { false }): Answer? {
    for (i in 0 until 2400) {
        Pung.door.open(method, target, body)?.let { return it }
        if (gone() || Pung.failed != null) return null
        Thread.sleep(50)
    }
    return null
}

/**
 * a web view that shows Pung's own pages. [handlers]: the page's words for the app around it
 * (window.webkit.messageHandlers.<name>), each heard on the main thread.
 */
@SuppressLint("SetJavaScriptEnabled", "ViewConstructor")
open class PungWeb(context: Context, private val handlers: Map<String, (Any?) -> Unit> = emptyMap()) : WebView(context) {
    private val main = Handler(Looper.getMainLooper())
    private val bodies = ConcurrentHashMap<String, ByteArrayOutputStream>()
    private val streams = ConcurrentHashMap<String, Stream>()

    private class Stream { @Volatile var answer: Answer? = null; @Volatile var gone = false }

    /** this device's web view is too old for the page (before version 87): said in its place */
    var tooOld = false; private set

    init {
        // (it fills what it is put into, and says so: with "as high as its content", which is what a view without a word on it
        // gets, Android answers a page's height: 100% with nothing, and the list of compartments was there and 0 high: 2026-12-22)
        layoutParams = android.view.ViewGroup.LayoutParams(android.view.ViewGroup.LayoutParams.MATCH_PARENT, android.view.ViewGroup.LayoutParams.MATCH_PARENT)
        settings.javaScriptEnabled = true
        settings.domStorageEnabled = true
        settings.mediaPlaybackRequiresUserGesture = false
        settings.allowFileAccess = false
        settings.allowContentAccess = false
        settings.textZoom = 100
        setBackgroundColor(Color.TRANSPARENT)
        overScrollMode = OVER_SCROLL_NEVER
        addJavascriptInterface(Words(), "PungApp")
        webViewClient = Client()
        if (WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER) &&
            WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            WebViewCompat.addWebMessageListener(this, "PungPort", setOf(PUNG_ORIGIN)) { _, m, _, _, reply -> m.data?.let { heard(it, reply) } }
            WebViewCompat.addDocumentStartJavaScript(this, bridge(context), setOf(PUNG_ORIGIN))
        } else tooOld = true
    }

    /** what the page calls straight away (on a thread of the web view's) */
    private inner class Words {
        @JavascriptInterface fun handlers(): String = this@PungWeb.handlers.keys.joinToString(",")
        @JavascriptInterface fun body(key: String, part: String) {
            bodies.getOrPut(key) { ByteArrayOutputStream() }.write(Base64.decode(part, Base64.DEFAULT))
        }
        @JavascriptInterface fun beacon(path: String) { work.execute { runCatching { Pung.call("POST", path) } } }
    }

    private fun heard(s: String, reply: JavaScriptReplyProxy) {
        val m = runCatching { JSONObject(s) }.getOrNull() ?: return
        when (val to = m.optString("to")) {
            "log" -> Log.w("pung", "page: ${m.opt("m")}")
            "stream" -> stream(m.getString("id"), m.getString("path"), reply)
            "stop" -> stop(m.getString("id"))
            else -> handlers[to]?.invoke(m.opt("m"))
        }
    }

    private fun stop(id: String) {
        val s = streams.remove(id) ?: return
        s.gone = true
        s.answer?.let { a -> work.execute { a.end() } }
    }

    /** an event stream: each part handed to the page as Pung writes it, whole characters only */
    private fun stream(id: String, path: String, reply: JavaScriptReplyProxy) {
        val s = Stream()
        streams[id] = s
        fun tell(t: String) = main.post { if (!s.gone || t.endsWith(" e")) runCatching { reply.postMessage(t) } }
        work.execute {
            val a = openWaiting("GET", path, null) { s.gone }
            s.answer = a
            if (a != null && !s.gone) {
                tell("$id h ${a.code}")
                val buf = ByteArray(1 shl 16)
                var kept = 0
                while (!s.gone) {
                    val n = a.read(buf, kept, buf.size - kept)
                    if (n < 0) break
                    val have = kept + n
                    val whole = wholeUtf8(buf, have)
                    if (whole > 0) tell("$id d " + String(buf, 0, whole, Charsets.UTF_8))
                    kept = have - whole
                    if (kept > 0) System.arraycopy(buf, whole, buf, 0, kept)
                }
            }
            a?.end()
            streams.remove(id)
            tell("$id e")
        }
    }

    private inner class Client : WebViewClient() {
        override fun shouldInterceptRequest(v: WebView, r: WebResourceRequest): WebResourceResponse? {
            val u = r.url
            // (of the world outside, pung.live alone: the network's recordings are played from index.pung.live)
            val h = u.host ?: ""
            if (u.scheme + "://" + h != PUNG_ORIGIN) return if (u.scheme == "data" || u.scheme == "blob" || u.scheme == "https" && (h == "pung.live" || h.endsWith(".pung.live"))) null else refused()
            val target = (u.encodedPath?.ifEmpty { "/" } ?: "/") + (u.encodedQuery?.let { "?$it" } ?: "")
            val key = r.requestHeaders.entries.firstOrNull { it.key.equals("X-Pung-Body", true) }?.value
            val body = key?.let { bodies.remove(it)?.toByteArray() }
            val a = openWaiting(r.method, target, body) ?: return refused()
            val type = a.type.substringBefore(';').trim().ifEmpty { "application/octet-stream" }
            val charset = a.type.substringAfter("charset=", "").trim().ifEmpty { if (type.startsWith("text/") || type.endsWith("json")) "utf-8" else null }
            // (Android takes no answer of 300 to 399 from an app: Pung's pages make none)
            val code = if (a.code in 300..399 || a.code < 100) 502 else a.code
            return WebResourceResponse(type, charset, code, REASONS[code] ?: "Answer", mapOf("Cache-Control" to "no-store"), AnswerStream(a))
        }

        private fun refused() = WebResourceResponse("text/plain", "utf-8", 503, "Not here", emptyMap(), ByteArrayInputStream(ByteArray(0)))

        // a link out of Pung (pung.live, a maker's repository) opens in the browser; the page itself stays
        override fun shouldOverrideUrlLoading(v: WebView, r: WebResourceRequest): Boolean {
            if (r.url.toString().startsWith("$PUNG_ORIGIN/")) return false
            openOutside(v.context, r.url)
            return true
        }

        // (the web view's own process went, most often for want of memory: without an answer the app would go with it)
        override fun onRenderProcessGone(v: WebView, d: android.webkit.RenderProcessGoneDetail): Boolean {
            Log.w("pung", "page: its process went (crashed: ${d.didCrash()})")
            ended()
            onGone?.invoke()
            return true
        }
    }

    /** the page's process went: whoever holds this web view makes a new one */
    var onGone: (() -> Unit)? = null

    private fun ended() { streams.keys.toList().forEach(::stop); bodies.clear() }

    /** asks the page something it may answer */
    fun js(code: String) = evaluateJavascript(code, null)

    override fun destroy() { ended(); super.destroy() }

    companion object {
        private val work = Executors.newCachedThreadPool { r -> Thread(r, "pung-page").apply { isDaemon = true } }
        private var script: String? = null
        private fun bridge(c: Context): String = script ?: c.assets.open("bridge.js").bufferedReader().readText().also { script = it }
        private val REASONS = mapOf(200 to "OK", 400 to "Bad Request", 403 to "Forbidden", 404 to "Not Found", 409 to "Conflict", 500 to "Error")

        fun openOutside(c: Context, u: Uri) {
            if (u.scheme != "http" && u.scheme != "https") return
            runCatching { c.startActivity(Intent(Intent.ACTION_VIEW, u).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
        }
    }
}

/** how many of the first n bytes are whole characters (a character cut in two waits for its rest) */
internal fun wholeUtf8(b: ByteArray, n: Int): Int {
    var i = n - 1
    var back = 0
    while (i >= 0 && back < 3 && (b[i].toInt() and 0xC0) == 0x80) { i--; back++ }
    if (i < 0) return n
    val lead = b[i].toInt() and 0xFF
    val need = when { lead >= 0xF0 -> 4; lead >= 0xE0 -> 3; lead >= 0xC0 -> 2; else -> 1 }
    return if (need > 1 && n - i < need) i else n
}

/** an answer as the web view reads it */
private class AnswerStream(private val a: Answer) : InputStream() {
    private var over = false
    override fun read(): Int { val one = ByteArray(1); return if (read(one, 0, 1) < 0) -1 else one[0].toInt() and 0xFF }
    override fun read(b: ByteArray, off: Int, len: Int): Int {
        if (over) return -1
        if (len == 0) return 0
        val n = a.read(b, off, len)
        if (n < 0) close()
        return n
    }
    override fun close() { if (!over) { over = true; a.end() } }
}
