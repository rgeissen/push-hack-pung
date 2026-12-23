// An instrument's own panel in the Rack: Pung's one drawing of it (src/web/window.js replaying Pung's view), the same on a
// Push, a Mac, an iPad and here (ios/shared/Rack/PanelView.swift). It is a page of strips, one for each compartment the
// player chose, under a bar to choose them with; its sounds stand in their place. Touch drives it as a pointer does. How
// tall it is the page says; the list of compartments it asks for comes in a popup, and what can be undone is said below.
package live.pung.android.rack

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.RectF
import android.text.InputType
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.inputmethod.BaseInputConnection
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputMethodManager
import android.widget.FrameLayout
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import androidx.compose.ui.window.PopupProperties
import kotlinx.coroutines.delay
import live.pung.android.Faceplates
import live.pung.android.PUNG_ORIGIN
import live.pung.android.PungWeb
import org.json.JSONArray
import org.json.JSONObject

/** what was done to the strips that can be taken back, and how */
class StripUndo(val text: String, val back: () -> Unit)

/** the web view and, beside it, the view nobody sees that Android's keyboard types into */
@SuppressLint("ViewConstructor")
private class PanelBox(context: Context, val device: Int) : FrameLayout(context) {
    var onDrawn: () -> Unit = {}
    var onHeight: (Float) -> Unit = {}
    var onAdd: (RectF) -> Unit = {}
    var onUndo: (String) -> Unit = {}
    var held: List<RectF>? = null   // where a drag is the instrument's (null: not said yet: everywhere)
    var sounds = false
    var plates = false
    val keys = TypedKeys(context) { k -> web.js("window.pungWindow && window.pungWindow.typed(${JSONObject.quote(k)})") }

    val web: PungWeb = object : PungWeb(context, mapOf(
        "drawn" to { _ -> onDrawn() },
        "type" to { m -> keys.want(m == true) },
        "strips" to { m -> (m as? JSONObject)?.let(::strips) })) {
        // a drag that starts on a control is the instrument's: what scrolls around it leaves it alone. From anywhere else
        // on the strips, which can be taller than the screen, the chain's view scrolls: the page says where its controls are
        @SuppressLint("ClickableViewAccessibility")
        override fun onTouchEvent(e: MotionEvent): Boolean {
            if (e.actionMasked == MotionEvent.ACTION_DOWN || e.actionMasked == MotionEvent.ACTION_POINTER_DOWN) {
                val d = resources.displayMetrics.density; val i = e.actionIndex
                if (held?.any { it.contains(e.getX(i) / d, e.getY(i) / d) } != false) parent.requestDisallowInterceptTouchEvent(true)
            }
            return super.onTouchEvent(e)
        }
    }

    init {
        web.contentDescription = "The instrument's panel"
        web.isVerticalScrollBarEnabled = false; web.isHorizontalScrollBarEnabled = false
        addView(web, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        addView(keys, LayoutParams(1, 1))
    }

    fun load() = web.loadUrl("$PUNG_ORIGIN/strips.html?n=$device" + (if (sounds) "&sounds=1" else "") + if (plates) "&plates=1" else "")

    private fun rect(a: JSONArray?): RectF? = if (a == null || a.length() != 4) null else {
        val x = a.optDouble(0).toFloat(); val y = a.optDouble(1).toFloat(); RectF(x, y, x + a.optDouble(2).toFloat(), y + a.optDouble(3).toFloat())
    }

    private fun strips(m: JSONObject) {
        fun n(k: String) = m.optDouble(k, 0.0).toFloat()
        when (m.optString("op")) {
            "height" -> if (n("h") > 0) onHeight(n("h"))
            "add" -> onAdd(RectF(n("x"), n("y"), n("x") + n("w"), n("y") + n("h")))
            "undo" -> onUndo(m.optString("t"))
            "held" -> held = m.optJSONArray("places")?.let { a -> (0 until a.length()).mapNotNull { rect(a.optJSONArray(it)) } } ?: emptyList()
        }
    }
}

/** Android's keyboard for the panel's page: the strip draws its search field itself; each letter typed here is the page's */
private class TypedKeys(context: Context, private val send: (String) -> Unit) : View(context) {
    private val imm = context.getSystemService(InputMethodManager::class.java)
    private var wanted = false
    init { isFocusable = true; isFocusableInTouchMode = true; importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO }

    fun want(on: Boolean) {
        wanted = on
        if (!on) { imm?.hideSoftInputFromWindow(windowToken, 0); clearFocus(); return }
        // (again a moment later: the web view takes the focus back just after the touch that asked for the keyboard)
        for (t in longArrayOf(0, 120, 350)) postDelayed({ if (wanted) { requestFocus(); imm?.showSoftInput(this, InputMethodManager.SHOW_IMPLICIT) } }, t)
    }

    override fun onCheckIsTextEditor() = true
    override fun onKeyDown(code: Int, e: KeyEvent): Boolean = when {
        !wanted -> super.onKeyDown(code, e)
        code == KeyEvent.KEYCODE_DEL -> { send("Backspace"); true }
        code == KeyEvent.KEYCODE_ENTER -> { send("\n"); true }
        e.unicodeChar != 0 && !e.isCtrlPressed -> { send(String(Character.toChars(e.unicodeChar))); true }
        else -> super.onKeyDown(code, e)
    }

    override fun onCreateInputConnection(a: EditorInfo): InputConnection {
        a.inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS or InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD
        a.imeOptions = EditorInfo.IME_ACTION_SEARCH or EditorInfo.IME_FLAG_NO_FULLSCREEN or EditorInfo.IME_FLAG_NO_EXTRACT_UI
        return object : BaseInputConnection(this, false) {
            private var composing = ""   // (what a keyboard that composes has shown so far: only the difference is typed)
            private fun change(to: String) {
                val same = composing.commonPrefixWith(to)
                repeat(composing.codePointCount(same.length, composing.length)) { send("Backspace") }
                to.substring(same.length).codePoints().forEach { send(String(Character.toChars(it))) }
            }
            override fun setComposingText(t: CharSequence, p: Int): Boolean { change(t.toString()); composing = t.toString(); return true }
            override fun commitText(t: CharSequence, p: Int): Boolean { change(t.toString()); composing = ""; return true }
            override fun finishComposingText(): Boolean { composing = ""; return true }
            override fun deleteSurroundingText(before: Int, after: Int): Boolean { repeat(before) { send("Backspace") }; return true }
            override fun performEditorAction(action: Int): Boolean { send("\n"); return true }
        }
    }
}

@Composable
fun PanelView(device: Int, sounds: Boolean, name: String, module: String, undo: (StripUndo) -> Unit) {
    val l = look
    val plates = Faceplates.light
    var drawn by remember { mutableStateOf(false) }
    var height by remember { mutableStateOf<Dp?>(null) }   // the page's own, once it has said it
    var adding by remember { mutableStateOf<RectF?>(null) }  // the list of compartments, from the button at this place in the page
    var life by remember { mutableIntStateOf(0) }           // (the page's process went: a new one)
    var box by remember { mutableStateOf<PanelBox?>(null) }
    val say by rememberUpdatedState(undo)
    Box(if (height != null) Modifier.fillMaxWidth().height(height!!) else Modifier.fillMaxWidth().aspectRatio(4.6f), Alignment.Center) {
        if (LocalInspectionMode.current) { RackPicture(module, Modifier.fillMaxWidth()); return@Box }   // (a test's drawing has no web view)
        key(life) {
            AndroidView({ c -> PanelBox(c, device).apply {
                this.sounds = sounds; this.plates = plates
                onDrawn = { drawn = true }
                onHeight = { h -> if (height != h.dp) height = h.dp }
                onAdd = { adding = it }
                onUndo = { t -> say(StripUndo(t) { web.js("window.pungWindow && window.pungWindow.undo()") }) }
                web.onGone = { drawn = false; life++ }
                box = this
                load()
            } }, Modifier.fillMaxSize(), onRelease = { it.keys.want(false); it.removeAllViews(); it.web.destroy() }, update = { b ->
                if (b.plates != plates) { b.plates = plates; b.web.js("window.pungWindow && window.pungWindow.faceplates($plates)") }
                // Panel | Sounds: told to the window, which shows the list or the panel whatever it shows now
                if (b.sounds != sounds) { b.sounds = sounds; b.web.js("window.pungWindow && window.pungWindow.sounds($sounds)") }
            })
        }
        if (box?.web?.tooOld == true) Say("This device's web view is too old for the panel. Update Android System WebView in the Play Store.", Type.subheadline, l.muted, Modifier.padding(16.dp))
        else if (!drawn) Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) { PungWait(20.dp); Say("Waking $name…", Type.subheadline, l.muted) }
        adding?.let { at -> Compartments(device, plates, at, { adding = null }) { was -> box?.web?.js("window.pungWindow && window.pungWindow.makers($was)") } }
    }
}

/** the list of an instrument's compartments (src/web/compartments.js), at the button that asked for it */
@Composable
private fun Compartments(device: Int, plates: Boolean, at: RectF, close: () -> Unit, maker: (JSONArray) -> Unit) {
    val l = look; val screen = LocalConfiguration.current
    val d = androidx.compose.ui.platform.LocalDensity.current
    val place = remember(at) { object : PopupPositionProvider {
        override fun calculatePosition(anchor: IntRect, window: IntSize, dir: LayoutDirection, size: IntSize): IntOffset = with(d) {
            val m = 8.dp.roundToPx()
            val x = anchor.left + at.centerX().dp.roundToPx() - size.width / 2
            val below = anchor.top + at.bottom.dp.roundToPx() + m; val above = anchor.top + at.top.dp.roundToPx() - m - size.height
            val y = if (below + size.height <= window.height - m) below else if (above >= m) above else window.height - m - size.height
            IntOffset(x.coerceIn(m, maxOf(m, window.width - size.width - m)), maxOf(m, y))
        }
    } }
    Popup(place, close, PopupProperties(focusable = true)) {
        val s = RoundedCornerShape(16.dp)
        Box(Modifier.width(minOf(404, screen.screenWidthDp - 16).dp).height(minOf(560, screen.screenHeightDp - 48).dp).shadow(18.dp, s).clip(s).background(l.panel).border(1.dp, l.line, s)) {
            AndroidView({ c -> PungWeb(c, mapOf("strips" to { m ->
                (m as? JSONObject)?.let { if (it.optString("op") == "maker") it.optJSONArray("was")?.let(maker) } })).apply {
                contentDescription = "Compartments"
                loadUrl("$PUNG_ORIGIN/compartments.html?n=$device" + if (plates) "&plates=1" else "")
            } }, Modifier.fillMaxSize(), onRelease = { it.destroy() })
        }
    }
}

/** what was done, and the way back, for six seconds (over the chain's view, wherever it is scrolled to) */
@Composable
fun UndoToast(undo: StripUndo?, over: () -> Unit, modifier: Modifier = Modifier) {
    val a11y = androidx.compose.ui.platform.LocalAccessibilityManager.current
    var last by remember { mutableStateOf<StripUndo?>(null) }
    if (undo != null) last = undo
    LaunchedEffect(undo) { if (undo != null) { delay(a11y?.calculateRecommendedTimeoutMillis(6000, containsControls = true, containsText = true) ?: 6000); over() } }
    AnimatedVisibility(undo != null, modifier, fadeIn(), fadeOut()) {
        Row(Modifier.padding(bottom = 18.dp).shadow(14.dp, RoundedCornerShape(50)).background(Color(0xFF17181A), RoundedCornerShape(50)).border(1.dp, Color.White.copy(alpha = 0.14f), RoundedCornerShape(50))
            .padding(start = 18.dp, end = 7.dp).semantics { liveRegion = LiveRegionMode.Polite }, Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
            Say(last?.text ?: "", Type.subheadline, Color.White, Modifier.weight(1f, false))
            PressButton("Undo", kind = Look3.Strong, height = 34.dp, fill = Color(0xFFFF8A1F)) { last?.back?.invoke(); over() }
        }
    }
}

/** what Save did and the buttons that follow, both in Pung's words (the page's are src/web/save.js), for nine seconds, or three and a half where none follow (longer where TalkBack asks) */
@Composable
fun SavedToast(store: RackStore, modifier: Modifier = Modifier) {
    val a11y = androidx.compose.ui.platform.LocalAccessibilityManager.current
    var naming by remember { mutableStateOf<SavedSound?>(null) }
    val now = store.saved
    var last by remember { mutableStateOf<SavedSound?>(null) }
    if (now != null) last = now
    LaunchedEffect(now?.at) { if (now != null) { val ms = if (now.next.isEmpty()) 3500L else 9000L; delay(a11y?.calculateRecommendedTimeoutMillis(ms, containsControls = now.next.isNotEmpty(), containsText = true) ?: ms); store.saved = null } }
    AnimatedVisibility(now != null, modifier, fadeIn(), fadeOut()) {
        val s = last ?: return@AnimatedVisibility
        Row(Modifier.padding(horizontal = 12.dp).padding(bottom = 18.dp).shadow(14.dp, RoundedCornerShape(24.dp)).background(Color(0xFF17181A), RoundedCornerShape(24.dp)).border(1.dp, Color.White.copy(alpha = 0.14f), RoundedCornerShape(24.dp))
            .padding(start = 18.dp, end = 7.dp).semantics { liveRegion = LiveRegionMode.Polite }, Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
            // (a press on the words sends them away: on a phone they stand over the panel)
            Say(s.says, Type.subheadline, Color.White, Modifier.weight(1f, false).press("Closes this") { store.saved = null }.padding(vertical = 12.dp).padding(end = if (s.next.isEmpty()) 11.dp else 0.dp))
            for ((what, words) in s.next) {
                val undo = what == "undo"
                PressButton(words, kind = if (undo) Look3.Strong else Look3.Plain, tint = Color.White, height = 34.dp, fill = Color(0xFFFF8A1F)) { when (what) {
                    "rename" -> { naming = s; store.saved = null }
                    "copy" -> store.saveSound(s.n, again = true)
                    "both" -> store.unsave(s.n, both = true)
                    "undo" -> store.unsave(s.n)
                } }
            }
        }
    }
    naming?.let { NameSheet(it.name, { naming = null }) { to -> store.renameSound(it.n, it.name, to) } }
}
