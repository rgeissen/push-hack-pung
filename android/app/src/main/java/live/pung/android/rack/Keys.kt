// Keys: every chain where it sits on the keyboard (ios/shared/Rack/RackKeys.swift). The 88 keys across the width, lit in
// each chain's hue by the keys it holds now; above them each chain a band over its keys. A chain's zone is set by dragging
// its band's ends, or by playing its lowest and its highest key. And the keyboard to play (RackPlayKeys.swift), docked
// under the Rack and under Chain: real multi-touch, a finger sliding along the keys plays each it reaches.
package live.pung.android.rack

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.Piano
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.PointerId
import androidx.compose.ui.input.pointer.changedToUpIgnoreConsumed
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import live.pung.android.prefs
import kotlin.math.abs

private const val FIRST = 21
private const val LAST = 108   // A0 to C8: the 88 keys
internal fun black(m: Int) = Math.floorMod(m, 12) in intArrayOf(1, 3, 6, 8, 10)

/** where each of the 88 keys is across a width: 52 white keys side by side, the black ones between them */
internal class KeyGeometry(val width: Float) {
    val white = width / 52; val black = white * 0.62f
    private val lefts = FloatArray(LAST - FIRST + 1).also { a -> var n = 0; for (m in FIRST..LAST) { a[m - FIRST] = n * white - if (black(m)) black / 2 else 0f; if (!black(m)) n++ } }
    fun left(m: Int) = lefts[m.coerceIn(FIRST, LAST) - FIRST]
    fun right(m: Int) = left(m) + if (black(m.coerceIn(FIRST, LAST))) black else white
    /** the key nearest to x (a band's end) */
    fun near(x: Float) = (FIRST..LAST).minBy { abs((left(it) + right(it)) / 2 - x) }
    /** the key under a finger: a black key where it reaches, else the white one */
    fun at(x: Float, y: Float, h: Float): Int =
        (if (y < h * 0.62f) (FIRST..LAST).firstOrNull { black(it) && x >= left(it) && x < right(it) } else null)
            ?: (FIRST..LAST).firstOrNull { !black(it) && x >= left(it) && x < right(it) } ?: near(x)
}

/** each key a chain holds now, in its chain's hue (a key two chains hold: the first one's) */
private fun litKeys(store: RackStore, l: Look): Map<Int, Color> {
    val out = HashMap<Int, Color>()
    store.chains.forEachIndexed { i, c -> store.heldKeys[c.id]?.forEach { out.getOrPut(it) { l.hue(i) } } }
    return out
}

private fun DrawScope.keyName(tm: TextMeasurer, m: Int, midX: Float, bottom: Float, size: Int, color: Color) {
    val t = tm.measure(RackText.note(m), Type.mono.copy(fontSize = size.sp, color = color), softWrap = false)
    drawText(t, topLeft = Offset(midX - t.size.width / 2f, bottom - t.size.height))
}

private data class Learn(val chain: Int, val since: Long, val keys: List<Int>)
private data class Zone(val id: Int, val lo: Int, val hi: Int)

@Composable
fun RackKeys(store: RackStore, modifier: Modifier = Modifier) {
    val l = look; val haptic = LocalHapticFeedback.current; val density = LocalDensity.current
    fun tick() = haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
    var learning by remember { mutableStateOf<Learn?>(null) }   // a zone being set by playing: the chain, the keys struck since
    var drag by remember { mutableStateOf<Zone?>(null) }        // a band's end being dragged: the zone under the finger
    fun start(c: RackChain) { learning = Learn(c.id, store.struck.lastOrNull()?.n ?: 0, emptyList()); tick() }
    /** the first two keys struck make the zone, lowest to highest */
    fun heard(keys: List<Int>) {
        val now = learning ?: return
        if (keys.isEmpty()) return
        val all = now.keys + keys
        if (all.size >= 2) { learning = null; store.set(now.chain, "key_lo" to minOf(all[0], all[1]), "key_hi" to maxOf(all[0], all[1])) } else learning = now.copy(keys = all)
        tick()
    }
    LaunchedEffect(store.struck) {
        val le = learning ?: return@LaunchedEffect
        val new = store.struck.filter { it.n > le.since }
        if (new.isEmpty()) return@LaunchedEffect
        learning = le.copy(since = new.last().n)   // (each key struck counted once)
        heard(new.map { it.key })
    }
    fun zone(c: RackChain) = drag?.takeIf { it.id == c.id } ?: Zone(c.id, c.keyLo, c.keyHi)
    val chosen = store.chain(store.selection)

    BoxWithConstraints(modifier.fillMaxWidth().background(l.ground).padding(horizontal = 16.dp, vertical = 14.dp)) {
        val phone = maxWidth < 600.dp; val h = maxHeight
        Column(verticalArrangement = Arrangement.spacedBy(14.dp)) {
            // what to do, and the selected chain's two ways to set its keys
            val words: @Composable (Modifier) -> Unit = { m ->
                val le = learning; val c = store.chain(le?.chain)
                Column(m.semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite }, Arrangement.spacedBy(2.dp)) {
                    Say(if (le == null || c == null) "Each chain plays the keys under its band." else if (le.keys.isEmpty()) "Play the lowest key of ${c.name}" else "${RackText.note(le.keys[0])}, now its highest key", Type.headline, if (le == null) l.fg else l.soundInk)
                    Say(if (le == null) "Drag a band's ends to set its keys, or choose a chain and play its lowest and highest key." else "On your keyboard or on the keys below.", Type.subheadline, l.muted)
                }
            }
            val ways: @Composable () -> Unit = {
                if (chosen != null) Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    if (learning == null) {
                        PressButton("Set by playing", Icons.Outlined.Piano, said = "Set the keys of ${chosen.name} by playing") { start(chosen) }
                        PressButton("All keys", said = "${chosen.name} plays all keys", enabled = chosen.keyLo != 0 || chosen.keyHi != 127) { store.set(chosen.id, "key_lo" to 0, "key_hi" to 127) }
                    } else PressButton("Cancel") { learning = null }
                }
            }
            if (phone) Column(verticalArrangement = Arrangement.spacedBy(8.dp)) { words(Modifier.fillMaxWidth()); ways() }
            else Row(Modifier.heightIn(min = 64.dp), Arrangement.spacedBy(12.dp)) { words(Modifier.weight(1f)); ways() }

            // the keyboard has its own share of the view, the same with one chain as with sixteen; the bands stand on the
            // keys they cover and share what is left between them, scrolling only past what a band's name needs
            val keysH = maxOf(if (h < 420.dp) 80.dp else 120.dp, h * 0.4f)
            val n = store.chains.size.coerceAtLeast(1)
            BoxWithConstraints(Modifier.weight(1f).fillMaxWidth(), Alignment.BottomStart) {
                val gap = if (n > 8) 3.dp else 6.dp
                val rh = maxOf(26.dp, (maxHeight - gap * (n - 1)) / n)
                val kb = remember(constraints.maxWidth) { KeyGeometry(constraints.maxWidth.toFloat()) }
                val scroll = rememberScrollState(Int.MAX_VALUE)
                Box(Modifier.fillMaxWidth().verticalScroll(scroll).height(rh * n + gap * (n - 1)).drawBehind {
                    for (m in 24..LAST step 12) drawRect(l.line.copy(alpha = 0.6f), Offset(kb.left(m), 0f), Size(1.dp.toPx(), size.height))
                }) {
                    store.chains.forEachIndexed { i, c -> key(c.id) {
                        Band(store, c, zone(c), l.hue(i), kb, density.density, rh, Modifier.offset(y = (rh + gap) * i), { store.selection = c.id; tick() }, { store.selection = c.id; start(c) },
                            { z -> if (z != drag) tick(); drag = z }, { drag?.let { store.set(it.id, "key_lo" to it.lo, "key_hi" to it.hi) }; drag = null })
                    } }
                }
            }
            Keyboard88(store, chosen?.let(::zone), learning != null, Modifier.fillMaxWidth().height(keysH)) { heard(listOf(it)) }
        }
    }
}

@Composable
private fun Band(store: RackStore, c: RackChain, z: Zone, hue: Color, kb: KeyGeometry, px: Float, height: Dp, modifier: Modifier, choose: () -> Unit, learn: () -> Unit, dragged: (Zone) -> Unit, done: () -> Unit) {
    val l = look
    val sel = store.selection == c.id
    val holds by remember(c.id) { derivedStateOf { !store.heldKeys[c.id].isNullOrEmpty() } }
    val x1 = kb.left(z.lo); val x2 = kb.right(z.hi); val least = 44 * px
    // (a zone narrower than a finger is drawn a finger wide, centred on its keys, and kept on the keyboard)
    val w = maxOf(least, x2 - x1); val x = if (x2 - x1 >= least) x1 else ((x1 + x2) / 2 - least / 2).coerceIn(0f, maxOf(0f, kb.width - least))
    val shape = RoundedCornerShape(8.dp); val wide = w / px
    fun nudge(lo: Boolean, by: Int): Boolean {
        val a = if (lo) (c.keyLo + by).coerceIn(0, c.keyHi) else c.keyLo; val b = if (lo) c.keyHi else (c.keyHi + by).coerceIn(c.keyLo, 127)
        store.set(c.id, "key_lo" to a, "key_hi" to b); return true
    }
    Box(modifier.offset(x = (x / px).dp).size((w / px).dp, height).then(if (holds) Modifier.shadow(6.dp, shape, ambientColor = hue, spotColor = hue).background(l.ground, shape) else Modifier)
        .background(hue.copy(alpha = if (sel) 0.30f else 0.20f), shape).border(if (sel) 2.dp else 1.dp, hue.copy(alpha = if (sel) 1f else 0.7f), shape).press(on = choose)
        .clearAndSetSemantics {
            contentDescription = "${c.name}, ${RackText.keys(z.lo, z.hi).replace("–", " to ")}"; selected = sel; role = Role.Button; onClick { choose(); true }
            customActions = listOf(CustomAccessibilityAction("Lowest key up") { nudge(true, 1) }, CustomAccessibilityAction("Lowest key down") { nudge(true, -1) },
                CustomAccessibilityAction("Highest key up") { nudge(false, 1) }, CustomAccessibilityAction("Highest key down") { nudge(false, -1) }, CustomAccessibilityAction("Set by playing") { learn(); true })
        }, Alignment.Center) {
        Row(Modifier.padding(horizontal = if (sel && wide > 120) 50.dp else 8.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
            Say(c.name, Type.subheadline.weight(600), lines = 1, modifier = Modifier.weight(1f, false))
            if (wide > 170) Say(RackText.keys(z.lo, z.hi), Type.mono, l.soft, lines = 1)
            val s = c.instrument?.name
            if (wide > 260 && s != null && s != c.name && !c.name.startsWith("$s ")) Say(s, Type.caption, l.soft, lines = 1)
        }
        if (sel) for (lo in listOf(true, false)) {
            val zone by rememberUpdatedState(z); val move by rememberUpdatedState(dragged); val end by rememberUpdatedState(done); val left by rememberUpdatedState(x); val width by rememberUpdatedState(w)
            // a band's end, under a finger: dragged, it follows the keys; let go, the zone is written
            Box(Modifier.align(if (lo) Alignment.CenterStart else Alignment.CenterEnd).size(44.dp, maxOf(44.dp, height).coerceAtMost(height)).pointerInput(kb, lo) {
                var at = 0f
                detectHorizontalDragGestures({ p -> at = (if (lo) left else left + width - 44 * px) + p.x }, { end() }, { end() }) { p, by ->
                    p.consume(); at += by
                    val k = kb.near(at)
                    move(if (lo) zone.copy(lo = minOf(k, zone.hi)) else zone.copy(hi = maxOf(k, zone.lo)))
                }
            }, Alignment.Center) { Box(Modifier.size(minOf(22.dp, height - 4.dp)).shadow(4.dp, CircleShape).background(l.fg, CircleShape).border(3.dp, hue, CircleShape)) }
        }
    }
}

@Composable
private fun Keyboard88(store: RackStore, ring: Zone?, learning: Boolean, modifier: Modifier, struck: (Int) -> Unit) {
    val l = look; val tm = rememberTextMeasurer(); val on by rememberUpdatedState(struck); val counts by rememberUpdatedState(learning)
    Canvas(modifier.background(Color(0xFF0F0F0F), RoundedCornerShape(6.dp)).semantics {
        contentDescription = "Keyboard"; val held = litKeys(store, l).keys
        stateDescription = if (held.isEmpty()) "no keys held" else held.sorted().joinToString { RackText.note(it) } + " held"
    }.pointerInput(Unit) { detectTapGestures { p -> if (counts) on(KeyGeometry(size.width.toFloat()).at(p.x, p.y, size.height.toFloat())) } }) {
        val kb = KeyGeometry(size.width); val lit = litKeys(store, l)
        fun key(m: Int, r: Rect, c: Color, round: Float) {
            drawRoundRect(lit[m] ?: c, r.topLeft, r.size, CornerRadius(round.dp.toPx()))
            if (ring != null && (m == ring.lo || m == ring.hi)) r.deflate(1.dp.toPx()).let { drawRoundRect(l.sound, it.topLeft, it.size, CornerRadius(round.dp.toPx()), Stroke(2.dp.toPx())) }
        }
        for (m in FIRST..LAST) if (!black(m)) {
            key(m, Rect(Offset(kb.left(m), 0f), Size(kb.white - 1.dp.toPx(), size.height)), Color(0xFFE6E6E6), 3f)
            if (m % 12 == 0 && kb.white > 13.dp.toPx()) keyName(tm, m, kb.left(m) + kb.white / 2, size.height - 3.dp.toPx(), 9, Color(0xFF4D4D4D))
        }
        for (m in FIRST..LAST) if (black(m)) key(m, Rect(Offset(kb.left(m), 0f), Size(kb.black, size.height * 0.62f)), Color(0xFF171717), 2f)
    }
}

// ---- the keyboard to play ----

@Composable
fun RackPlayKeys(store: RackStore, modifier: Modifier = Modifier) {
    val l = look; val ctx = LocalContext.current
    var from by remember { mutableIntStateOf(ctx.prefs().getInt("playkeys.from", 60)) }   // the octave it begins on (C3 = 60), kept
    BoxWithConstraints(modifier.fillMaxWidth().background(l.panel).drawBehind { drawRect(l.line, size = Size(size.width, 1.dp.toPx())) }) {
        val count = if (maxWidth < 600.dp) 17 else 29   // (a phone's width: an octave and a few keys, each still a finger wide)
        fun go(to: Int) { from = to.coerceIn(24, 96); ctx.prefs().edit().putInt("playkeys.from", from).apply() }
        Column(Modifier.padding(top = 4.dp)) {
            Row(Modifier.padding(horizontal = 16.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                val c = store.chain(store.selection)
                Say(if (c != null) "KEYS · PLAYS ${c.name.uppercase()}" else "KEYS · PLAYS THE RACK BY ITS ZONES", Type.mono.weight(500), l.muted, Modifier.weight(1f), 2)
                store.struck.lastOrNull()?.let { Say("LAST ${RackText.note(it.key)}", Type.monoStrong, l.fg, lines = 1) }
                IconPress(Icons.AutoMirrored.Outlined.KeyboardArrowLeft, "An octave down", enabled = from > 24) { go(from - 12) }
                Say("${RackText.note(from)}–${RackText.note(from + count - 1)}", Type.mono, l.fg, lines = 1)
                IconPress(Icons.AutoMirrored.Outlined.KeyboardArrowRight, "An octave up", enabled = from < 96) { go(from + 12) }
            }
            PlayableKeys(store, from, count, Modifier.fillMaxSize().padding(start = 16.dp, end = 16.dp, bottom = 10.dp))
        }
    }
}

/** the keys themselves: every finger its own key */
@Composable
internal fun PlayableKeys(store: RackStore, from: Int, count: Int, modifier: Modifier = Modifier) {
    val l = look; val tm = rememberTextMeasurer()
    val keys = from until from + count; val whites = keys.filter { !black(it) }
    val down = remember(from, count) { mutableStateMapOf<PointerId, Int>() }   // finger -> the key it holds
    fun rect(m: Int, s: Size): Rect {
        val w = s.width / whites.size
        if (!black(m)) return Rect(Offset(whites.indexOf(m) * w, 0f), Size(w, s.height))
        return Rect(Offset((whites.indexOf(m - 1) + 1) * w - w * 0.3f, 0f), Size(w * 0.6f, s.height * 0.6f))
    }
    DisposableEffect(from, count) { onDispose { down.values.toSet().forEach { store.note(it, false) } } }   // (no key hangs)
    Canvas(modifier.semantics { contentDescription = "Keyboard" }.pointerInput(from, count) {
        fun at(p: Offset): Int? { val s = Size(size.width.toFloat(), size.height.toFloat()); return keys.firstOrNull { black(it) && rect(it, s).contains(p) } ?: whites.firstOrNull { rect(it, s).contains(p) } }
        fun put(id: PointerId, m: Int?) {
            val was = down[id]
            if (was == m) return
            if (was != null) { down.remove(id); if (was !in down.values) store.note(was, false) }
            if (m != null) { val fresh = m !in down.values; down[id] = m; if (fresh) store.note(m, true) }
        }
        try {
            awaitPointerEventScope { while (true) {
                val e = awaitPointerEvent()
                for (c in e.changes) { put(c.id, if (c.changedToUpIgnoreConsumed() || !c.pressed) null else at(c.position)); c.consume() }
            } }
        } finally { down.keys.toList().forEach { put(it, null) } }   // (the gesture taken away: every key let go)
    }) {
        val lit = litKeys(store, l); val held = down.values.toSet()
        fun shape(r: Rect, round: Float) = Path().apply { val c = CornerRadius(round.dp.toPx()); addRoundRect(RoundRect(r, bottomLeft = c, bottomRight = c)) }
        for (m in whites) {
            val r = rect(m, size).let { Rect(it.left + 1.dp.toPx(), it.top, it.right - 1.dp.toPx(), it.bottom) }
            val p = shape(r, 7f)
            drawPath(p, if (m in held) l.soundBack else lit[m] ?: Color(0xFFF7F7F7)); drawPath(p, Color(0xFFB8B8B8), style = Stroke(1.dp.toPx()))
            if (m % 12 == 0) keyName(tm, m, r.center.x, r.bottom - 6.dp.toPx(), 10, if (m in held && l.dark) l.fg else Color(0xFF595959))
        }
        for (m in keys) if (black(m)) drawPath(shape(rect(m, size), 4f), if (m in held) l.sound else lit[m] ?: Color(0xFF171717))
    }
}
