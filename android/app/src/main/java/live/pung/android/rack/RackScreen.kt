// The Pung Rack (ios/shared/Rack/RackScreen.swift): it opens on every chain at once; Keys shows every chain where it sits
// on the keyboard; Chain is the chain you play, the list of chains beside it (folded or open), or on a phone the list
// that leads into one.
package live.pung.android.rack

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowLeft
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.KeyboardDoubleArrowLeft
import androidx.compose.material.icons.outlined.KeyboardDoubleArrowRight
import androidx.compose.material.icons.outlined.LibraryAdd
import androidx.compose.material.icons.outlined.MoreHoriz
import androidx.compose.material.icons.outlined.Piano
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isMetaPressed
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import live.pung.android.Pung
import live.pung.android.SyncMark
import live.pung.android.prefs
import kotlin.math.roundToInt

@Composable
fun RackScreen(store: RackStore, openSync: () -> Unit, modifier: Modifier = Modifier, startMode: RackMode = RackMode.Rack) {
    val l = look; val prefs = LocalContext.current.prefs()
    if (!store.ready) { RackWaiting(modifier); return }
    var mode by rememberSaveable { mutableStateOf(startMode) }
    var density by rememberSaveable { mutableStateOf(RackDensity.Auto) }
    var adding by remember { mutableStateOf<AddTarget?>(null) }
    var settings by remember { mutableStateOf<RackChain?>(null) }
    var naming by remember { mutableStateOf(false) }
    var inside by rememberSaveable { mutableStateOf(false) }   // (a phone: into the chain, past the list)
    var playKeys by remember { mutableStateOf(prefs.getBoolean("rack.playkeys", true)) }
    // the list of chains folded, as the player last had it: upright (folded to begin with), and on its side
    var foldedUpright by remember { mutableStateOf(prefs.getBoolean("chains.folded.upright", true)) }
    var foldedWide by remember { mutableStateOf(prefs.getBoolean("chains.folded.wide", false)) }
    fun into(id: Int) { store.selection = id; mode = RackMode.Chain; inside = true }
    // a new chain made with its Sound: into it, where its panel is (the overview stays one press away)
    LaunchedEffect(store.arrived) { store.arrived?.let { into(it); store.arrived = null } }
    val keysHere = remember { FocusRequester() }
    val inspect = LocalInspectionMode.current
    LaunchedEffect(mode, adding, settings, naming) { if (!inspect && adding == null && settings == null && !naming) runCatching { keysHere.requestFocus() } }

    /** the keys a hardware keyboard reaches: Ctrl 0 the Rack, 1 to 9 a chain, N, S, D, K, Shift K; ↑ ↓ → M S in the Rack */
    fun pressed(e: androidx.compose.ui.input.key.KeyEvent): Boolean {
        if (e.type != KeyEventType.KeyDown) return false
        val c = store.chain(store.selection)
        if (e.isCtrlPressed || e.isMetaPressed) {
            val digits = listOf(Key.One, Key.Two, Key.Three, Key.Four, Key.Five, Key.Six, Key.Seven, Key.Eight, Key.Nine)
            when {
                e.key == Key.Zero -> mode = RackMode.Rack
                e.key == Key.K && e.isAltPressed -> { playKeys = !playKeys; prefs.edit().putBoolean("rack.playkeys", playKeys).apply() }
                e.key == Key.K && e.isShiftPressed -> mode = RackMode.Keys
                e.key == Key.K && c != null -> adding = AddTarget(c.id, RackKind.Sound)
                e.key == Key.D && c != null -> store.duplicate(c.id)
                e.key == Key.N -> adding = AddTarget(null, RackKind.Sound)
                e.key == Key.S -> naming = true
                e.key in digits -> store.chains.getOrNull(digits.indexOf(e.key))?.let { into(it.id) } ?: return false
                else -> return false
            }
            return true
        }
        if (mode != RackMode.Rack || e.isAltPressed) return false
        fun step(d: Int) { val ids = store.chains.map { it.id }; if (ids.isNotEmpty()) { val i = ids.indexOf(store.selection); store.selection = ids[(if (i < 0) (if (d > 0) 0 else ids.size - 1) else i + d).coerceIn(0, ids.size - 1)] } }
        when (e.key) {
            Key.DirectionUp -> step(-1)
            Key.DirectionDown -> step(1)
            Key.DirectionRight, Key.Enter -> if (c != null) into(c.id)
            Key.M -> if (c != null) store.set(c.id, "mute" to !c.mute)
            Key.S -> if (c != null) store.set(c.id, "solo" to !c.solo)
            else -> return false
        }
        return true
    }

    BoxWithConstraints(modifier.fillMaxSize().background(l.ground).onKeyEvent(::pressed).focusRequester(keysHere).focusable()) {
        val phone = maxWidth < 600.dp; val low = maxHeight < 480.dp
        // (its share of the window; on a phone on its side there is no room for it beside anything else)
        val dock = playKeys && mode != RackMode.Keys
        val dockH = if (low) (maxHeight * 0.42f) else (maxHeight * 0.26f).coerceIn(150.dp, 250.dp)
        Column {
            RackBar(store, mode, { mode = it; inside = false }, density, { density = it }, { adding = AddTarget(null, RackKind.Sound) }, { naming = true },
                if (mode == RackMode.Keys) null else playKeys, { playKeys = it; prefs.edit().putBoolean("rack.playkeys", it).apply() })
            Box(Modifier.weight(1f)) {
                when (mode) {
                    RackMode.Rack -> RackOverview(store, density, { density = it }, ::into, { adding = it }, { settings = it }, Modifier.fillMaxSize())
                    RackMode.Keys -> RackKeys(store, Modifier.fillMaxSize())
                    RackMode.Chain -> if (phone) Stacked(store, inside, { inside = it }, openSync, { adding = it }) { settings = it }
                    else BoxWithConstraints {
                        val upright = maxWidth < 900.dp
                        val folded = if (upright) foldedUpright else foldedWide
                        val w = if (folded) 112.dp else (maxWidth * 0.42f).coerceIn(260.dp, 320.dp)
                        Row {
                            ChainList(store, folded, {
                                if (upright) foldedUpright = !folded else foldedWide = !folded
                                prefs.edit().putBoolean(if (upright) "chains.folded.upright" else "chains.folded.wide", !folded).apply()
                            }, openSync, { adding = it }, { settings = it }, (if (reduceMotion()) Modifier else Modifier.animateContentSize()).width(w)) { store.selection = it }
                            Box(Modifier.fillMaxHeight().width(1.dp).background(l.line))
                            Detail(store, { adding = it }) { settings = it }
                        }
                    }
                }
                RackNotice(store, Modifier.align(Alignment.BottomCenter))
            }
            if (dock) RackPlayKeys(store, Modifier.height(dockH))
            if (mode != RackMode.Chain && !low) Row(Modifier.fillMaxWidth().background(l.panel).drawBehind { drawRect(l.line, Offset.Zero, Size(size.width, 1.dp.toPx())) }.padding(horizontal = 20.dp, vertical = 2.dp),
                Arrangement.spacedBy(16.dp), Alignment.CenterVertically) { SyncMark(openSync, Modifier.weight(1f)); FootLine(store) }
        }
    }
    adding?.let { AddSheet(store, it) { adding = null } }
    settings?.let { ChainSettings(store, it) { settings = null } }
    if (naming) RackKeepSheet(store) { naming = false }
}

@Composable
private fun Detail(store: RackStore, adding: (AddTarget) -> Unit, settings: (RackChain) -> Unit) {
    val c = store.chain(store.selection)
    if (c != null) ChainDetail(store, c, adding, settings)
    else Column(Modifier.fillMaxSize().padding(40.dp), Arrangement.spacedBy(8.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        Say("No chain", Type.title2); Say("Add a chain, then an instrument to play in it.", Type.subheadline, look.muted)
    }
}

/** on a phone the chains are a list that leads into one */
@Composable
private fun Stacked(store: RackStore, inside: Boolean, go: (Boolean) -> Unit, openSync: () -> Unit, adding: (AddTarget) -> Unit, settings: (RackChain) -> Unit) {
    if (!inside || store.chain(store.selection) == null) { ChainList(store, false, null, openSync, adding, settings, Modifier.fillMaxWidth()) { store.selection = it; go(true) }; return }
    BackHandler { go(false) }
    Column {
        Row(Modifier.fillMaxWidth().background(look.panel).press { go(false) }.padding(horizontal = 8.dp).heightIn(min = 44.dp), verticalAlignment = Alignment.CenterVertically) {
            Sym(Icons.AutoMirrored.Outlined.KeyboardArrowLeft, 26.dp, look.sound); Say("Chains", Type.body, look.sound)
        }
        Detail(store, adding, settings)
    }
}

/** the chains: open, or folded to a narrow list where every chain stays one tap away ([fold] null: it cannot fold) */
@Composable
private fun ChainList(store: RackStore, folded: Boolean, fold: (() -> Unit)?, openSync: () -> Unit, adding: (AddTarget) -> Unit, settings: (RackChain) -> Unit, modifier: Modifier, choose: (Int) -> Unit) {
    val l = look
    var menu by remember { mutableStateOf(false) }
    Column(modifier.fillMaxHeight().background(l.panel)) {
        Row(Modifier.fillMaxWidth().padding(start = 8.dp, end = 8.dp, top = 8.dp, bottom = 2.dp), if (folded) Arrangement.Center else Arrangement.Start, Alignment.CenterVertically) {
            if (!folded) {
                Say("Chains", Type.headline, modifier = Modifier.weight(1f).padding(start = 14.dp).semantics { heading() })
                Box {
                    IconPress(Icons.Outlined.MoreHoriz, "More", color = l.sound) { menu = true }
                    val c = store.chain(store.selection)
                    PungMenu(menu, { menu = false }) { listOf(MenuItem("Add an instrument", Icons.Outlined.Piano, enabled = c != null) { c?.let { adding(AddTarget(it.id, RackKind.Sound)) } },
                        MenuItem("Duplicate the chain", Icons.Outlined.LibraryAdd, enabled = c != null) { c?.let { store.duplicate(it.id) } }) }
                }
            }
            if (fold != null) IconPress(if (folded) Icons.Outlined.KeyboardDoubleArrowRight else Icons.Outlined.KeyboardDoubleArrowLeft, if (folded) "Open the list of chains" else "Fold the list of chains", color = l.sound, on = fold)
        }
        LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            items(store.chains, { it.id }) { c -> if (folded) ChainTile(store, c, { settings(c) }) { choose(c.id) } else ChainRow(store, c, { settings(c) }) { choose(c.id) } }
        }
        if (folded) Box(Modifier.fillMaxWidth().padding(vertical = 8.dp), Alignment.Center) { SyncMark(openSync, small = true) }
        else Column(Modifier.padding(horizontal = 20.dp, vertical = 8.dp)) { SyncMark(openSync); FootLine(store) }
    }
}

// ---- waiting and what was refused ----

/** Pung starts a moment after the app (it lays its instruments out): said, never a blank window */
@Composable
fun RackWaiting(modifier: Modifier = Modifier) {
    val l = look; val failed = Pung.failed
    Column(modifier.fillMaxSize().background(l.ground).padding(40.dp), Arrangement.spacedBy(14.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        PungMark(56.dp, working = failed == null)
        Say(if (failed == null) "Pung is waking its instruments" else "Pung could not start", Type.headline)
        androidx.compose.material3.Text(failed ?: "The Rack opens as soon as they are ready. The first time takes a little longer.", style = Type.subheadline, color = l.muted, textAlign = TextAlign.Center)
    }
}

/** a long change while it runs, and a refusal after it, at the foot of the window */
@Composable
private fun RackNotice(store: RackStore, modifier: Modifier) {
    val l = look
    val now = store.doing?.let { "$it…" } ?: store.problem ?: store.told
    var last by remember { mutableStateOf("") }
    if (now != null) last = now
    AnimatedVisibility(now != null, modifier, fadeIn(), fadeOut()) {
        Row(Modifier.padding(16.dp).background(l.raise2, RoundedCornerShape(50)).border(1.dp, l.line2, RoundedCornerShape(50)).press { store.problem = null }.padding(horizontal = 16.dp, vertical = 10.dp).semantics { liveRegion = LiveRegionMode.Polite },
            Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
            val bad = store.doing == null && store.problem != null
            if (store.doing != null) PungWait() else Sym(if (bad) Icons.Outlined.WarningAmber else Icons.Outlined.CheckCircle, 18.dp, if (bad) l.warn else l.fg)
            Say(last, Type.subheadline, if (bad) l.warn else l.fg)
        }
    }
}

/** the tempo and the load at the Rack's foot: the only one that reads the load */
@Composable
private fun FootLine(store: RackStore) = Say(listOfNotNull(store.doc?.tempo?.let(RackText::bpm), "load ${(store.load * 100).roundToInt()}%").joinToString(" · "), Type.mono.copy(fontSize = 13.sp()), look.fg, lines = 1)

private fun Int.sp() = androidx.compose.ui.unit.TextUnit(toFloat(), androidx.compose.ui.unit.TextUnitType.Sp)
