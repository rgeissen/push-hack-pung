// This device's own deployment site: Pung's own page, the same page every Pung has (src/web), in the app
// (ios/app/PageHost.swift). One web view for the whole app, moved between the sections by the page's own routing, so it
// keeps its state between them. The page knows it is in the app by the message handler given to it: it then has no bar of
// its own (the rail is it), and its sign-in is the app's (SyncJoin). Its dialogs are shown natively, a file it asks for is
// chosen with Android's own picker, and a link out of Pung opens in the browser.
package live.pung.android

import android.annotation.SuppressLint
import android.app.Activity
import android.app.AlertDialog
import android.content.Intent
import android.net.Uri
import android.os.Message
import android.view.ViewGroup
import android.webkit.JsPromptResult
import android.webkit.JsResult
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebView
import android.widget.EditText
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.QueueMusic
import androidx.compose.material.icons.outlined.Layers
import androidx.compose.material.icons.outlined.Piano
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.ViewAgenda
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.viewinterop.AndroidView
import live.pung.android.rack.Say
import live.pung.android.rack.Type
import live.pung.android.rack.look
import org.json.JSONObject

/** the app's sections: the Rack, then those of Pung's own page in its order (src/web/modules.js, route) */
enum class Section(val title: String, val icon: ImageVector, val hash: String) {
    Rack("Rack", Icons.Outlined.ViewAgenda, ""),
    Instruments("Instruments", Icons.Outlined.Piano, "#modules"),
    Presets("Presets", Icons.AutoMirrored.Outlined.QueueMusic, "#library"),
    Stacks("Stacks", Icons.Outlined.Layers, "#stacks"),
    Setup("Setup", Icons.Outlined.Settings, "#setup"),
}

/** the one web view of the page, for the life of its activity */
class PageHost(private val a: Activity, private val pick: (Intent, ValueCallback<Array<Uri>>) -> Boolean, private val background: (Boolean) -> Unit, private val join: () -> Unit) {
    /** (the page's process went: a new web view) */
    var life by mutableIntStateOf(0); private set
    private var web: PungWeb? = null
    private var section = Section.Setup
    private var loaded = false

    @SuppressLint("ClickableViewAccessibility")
    fun view(): PungWeb = web ?: PungWeb(a, mapOf("pung" to { m -> android.util.Log.w("pung", "page: $m") },
        "pungApp" to { m -> (m as? JSONObject)?.let { if (it.optString("do") == "join") join() else if (it.optString("do") == "background") background(it.optBoolean("on")) } })).also { w ->
        web = w; loaded = false
        w.webChromeClient = Dialogs()
        w.settings.setSupportMultipleWindows(true)
        w.onGone = { drop(); life++ }
    }

    fun show(s: Section) {
        section = s
        val w = view()
        if (!loaded) { loaded = true; w.loadUrl("$PUNG_ORIGIN/${s.hash}") } else w.js("if (location.hash !== '${s.hash}') location.hash = '${s.hash}';")
    }

    fun reload() { web?.reload() }
    fun drop() { web?.let { (it.parent as? ViewGroup)?.removeView(it); it.destroy() }; web = null }

    private inner class Dialogs : WebChromeClient() {
        private fun ask(words: String, cancel: (() -> Unit)?, view: EditText? = null, ok: () -> Unit) {
            if (a.isFinishing) { (cancel ?: ok)(); return }
            AlertDialog.Builder(a).setMessage(words).setPositiveButton("OK") { _, _ -> ok() }.setOnCancelListener { (cancel ?: ok)() }
                .apply { if (cancel != null) setNegativeButton("Cancel") { _, _ -> cancel() }; if (view != null) setView(view) }.show()
        }
        override fun onJsAlert(v: WebView, u: String, m: String, r: JsResult): Boolean { ask(m, null) { r.confirm() }; return true }
        override fun onJsConfirm(v: WebView, u: String, m: String, r: JsResult): Boolean { ask(m, r::cancel) { r.confirm() }; return true }
        override fun onJsPrompt(v: WebView, u: String, m: String, d: String?, r: JsPromptResult): Boolean {
            val f = EditText(a).apply { setText(d ?: ""); setSingleLine(); selectAll() }
            ask(m, r::cancel, f) { r.confirm(f.text.toString()) }
            return true
        }
        override fun onShowFileChooser(v: WebView, done: ValueCallback<Array<Uri>>, p: FileChooserParams): Boolean {
            // (any file: Android knows no type for a .wtable or a .syx, and would grey them out)
            val i = Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*").putExtra(Intent.EXTRA_ALLOW_MULTIPLE, p.mode == FileChooserParams.MODE_OPEN_MULTIPLE)
            return pick(i, done)
        }
        // window.open, or a link with target=_blank: out to the browser when it leaves Pung, else here
        override fun onCreateWindow(v: WebView, dialog: Boolean, gesture: Boolean, result: Message): Boolean {
            val t = WebView(a)
            t.webViewClient = object : android.webkit.WebViewClient() {
                override fun shouldOverrideUrlLoading(w: WebView, r: android.webkit.WebResourceRequest): Boolean {
                    if (r.url.toString().startsWith("$PUNG_ORIGIN/")) v.loadUrl(r.url.toString()) else PungWeb.openOutside(a, r.url)
                    w.post { w.destroy() }
                    return true
                }
            }
            (result.obj as WebView.WebViewTransport).webView = t
            result.sendToTarget()
            return true
        }
    }
}

@Composable
fun PageTab(host: PageHost, section: Section, modifier: Modifier = Modifier) = Box(modifier.fillMaxSize().background(look.ground).imePadding(), Alignment.Center) {
    if (LocalInspectionMode.current) { Say(section.title, Type.title); return@Box }
    key(host.life) {
        AndroidView({ host.view().also { (it.parent as? ViewGroup)?.removeView(it) } }, Modifier.fillMaxSize(), update = { host.show(section) })
        if (host.view().tooOld) Say("This device's web view is too old for this page. Update Android System WebView in the Play Store.", Type.subheadline)
    }
}
