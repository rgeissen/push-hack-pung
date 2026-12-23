// The chain you play (ios/shared/Rack/RackScreen.swift, ChainDetail): its signal path as cards, its instrument's strips,
// its level; and the list of chains beside it, open or folded.
package live.pung.android.rack

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.outlined.QueueMusic
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.CloseFullscreen
import androidx.compose.material.icons.outlined.OpenInFull
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.Piano
import androidx.compose.material.icons.outlined.PowerSettingsNew
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp

// ---- a chain in the list ----

/** a row of the list of chains: chosen by a press, its menu when held */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun ChainPress(store: RackStore, chain: RackChain, settings: () -> Unit, choose: () -> Unit, content: @Composable () -> Unit) {
    val l = look; val on = chain.id == store.selection
    var menu by remember { mutableStateOf(false) }
    Box(Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(if (on) l.raise2 else androidx.compose.ui.graphics.Color.Transparent)
        .combinedClickable(remember { MutableInteractionSource() }, null, onLongClickLabel = "More", onLongClick = { menu = true }, onClick = choose)
        .semantics(mergeDescendants = true) { contentDescription = RackText.spoken(chain); selected = on; role = Role.Button }) {
        content()
        PungMenu(menu, { menu = false }) { chainMenu(store, chain, settings) }
    }
}

@Composable
fun ChainRow(store: RackStore, chain: RackChain, settings: () -> Unit, choose: () -> Unit) = ChainPress(store, chain, settings, choose) {
    val l = look
    Row(Modifier.clearAndSetSemantics { }.padding(horizontal = 12.dp, vertical = 12.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
        Column(Modifier.weight(1f), Arrangement.spacedBy(5.dp)) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                Say(chain.name, Type.headline, l.fg, Modifier.weight(1f, false), 1)
                Say(RackText.zone(chain), Type.mono, l.muted, lines = 1)
                if (chain.mute) Say("muted", Type.monoStrong, l.soundInk, lines = 1)
                if (chain.solo) Say("solo", Type.monoStrong, l.live, lines = 1)
            }
            if (chain.devices.isEmpty()) Say("No instrument yet", Type.subheadline, l.muted)
            else androidx.compose.material3.Text(buildAnnotatedString {   // (one text: it wraps, never cut off)
                chain.devices.forEachIndexed { i, d ->
                    if (i > 0) withStyle(SpanStyle(l.muted)) { append("  ›  ") }
                    withStyle(SpanStyle(l.kind(d.kind))) { append("● ") }
                    val s = d.kind == "instrument"
                    withStyle(SpanStyle(if (d.bypass) l.muted else if (s) l.fg else l.soft, fontWeight = if (s) FontWeight(600) else null, textDecoration = if (d.bypass) TextDecoration.LineThrough else null)) { append(d.name) }
                }
            }, style = Type.subheadline)
        }
        RackMeter(level = { if (chain.mute) 0.0 else store.levels[chain.id] ?: 0.0 })
    }
}

/** a chain in the folded list */
@Composable
fun ChainTile(store: RackStore, chain: RackChain, settings: () -> Unit, choose: () -> Unit) = ChainPress(store, chain, settings, choose) {
    val l = look
    Row(Modifier.clearAndSetSemantics { }.heightIn(min = 58.dp).padding(start = 9.dp, end = 7.dp, top = 9.dp, bottom = 9.dp), Arrangement.spacedBy(4.dp), Alignment.CenterVertically) {
        Column(Modifier.weight(1f), Arrangement.spacedBy(2.dp)) {
            Say(chain.name, Type.subheadline.weight(600), if (chain.mute) l.muted else l.fg, decoration = if (chain.mute) TextDecoration.LineThrough else null)
            Say(chain.instrument?.name ?: chain.devices.firstOrNull()?.name ?: "Empty", Type.caption2, if (chain.solo) l.live else l.muted)
        }
        RackMeter(level = { if (chain.mute) 0.0 else store.levels[chain.id] ?: 0.0 })
    }
}

// ---- the chain ----

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ChainDetail(store: RackStore, chain: RackChain, adding: (AddTarget) -> Unit, settings: (RackChain) -> Unit, modifier: Modifier = Modifier) {
    val l = look
    // (a device pressed in the overview is the one shown: RackStore.wanted)
    var shown by remember(chain.id) { mutableStateOf(store.takeWanted()) }
    var sounds by remember(chain.id) { mutableStateOf(false) }
    val device = chain.device(shown)
    var undo by remember(device?.n) { mutableStateOf<StripUndo?>(null) }   // the last choice of strips, while it can be taken back
    LaunchedEffect(store.wanted) { store.wanted?.let { w -> if (chain.devices.any { it.id == w }) { shown = store.takeWanted(); sounds = false } } }
    BoxWithConstraints(modifier.fillMaxSize().background(l.ground)) {
        val phone = maxWidth < 600.dp
        Column(Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(if (phone) 12.dp else 18.dp), Arrangement.spacedBy(18.dp)) {
            val facts = RackText.zone(chain) + (if (chain.velLo > 1 || chain.velHi < 127) " · velocity ${chain.velLo}–${chain.velHi}" else " · every velocity") +
                if (chain.transpose != 0) " · ${if (chain.transpose > 0) "+" else ""}${chain.transpose} st" else ""
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Column(Modifier.weight(1f), Arrangement.spacedBy(2.dp)) {
                    Say(chain.name, if (phone) Type.title else Type.largeTitle, modifier = Modifier.semantics { heading() })
                    Say(facts, Type.monoSub, l.muted)
                }
                PressButton(if (phone) null else "Channel & keys", Icons.Outlined.Piano, said = "Channel & keys") { settings(chain) }
            }
            // MIDI FX › Sound › Audio FX, each a card, every card in view: a long chain wraps to a second row
            val path: @Composable () -> Unit = {
                AddButton(RackKind.Midi, "Add a MIDI FX") { adding(AddTarget(chain.id, RackKind.Midi)) }
                chain.devices.forEachIndexed { i, d -> key(d.id) {
                    DeviceCard(store, chain, d, i, d.id == device?.id, { shown = d.id; sounds = false }) { shown = d.id; sounds = true }
                    if (i < chain.devices.size - 1) Sym(Icons.AutoMirrored.Outlined.ArrowForward, 18.dp, l.muted)
                } }
                if (chain.instrument == null) AddButton(RackKind.Sound, "Choose a Sound") { adding(AddTarget(chain.id, RackKind.Sound)) }
                AddButton(RackKind.Audio, "Add an Audio FX") { adding(AddTarget(chain.id, RackKind.Audio)) }
            }
            // (a phone upright: one line that scrolls, the maker named under the instrument, so its panel is in view)
            if (phone) PathScroller(content = path)
            else FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp), itemVerticalAlignment = Alignment.CenterVertically) { path() }
            if (device != null) StripCard(store, device, store.module(device.module), if (phone) ({ store.large = device }) else null, sounds, { sounds = it }) { undo = it }
            else Column(Modifier.fillMaxWidth().heightIn(min = 180.dp).dashed(l.line2, 14.dp).press { adding(AddTarget(chain.id, RackKind.Sound)) }.padding(16.dp),
                Arrangement.spacedBy(10.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
                Sym(Icons.Outlined.Piano, 36.dp); Say("Choose an instrument for ${chain.name}", Type.headline); Say("Its controls show here.", Type.subheadline, l.muted)
            }
            Box(Modifier.card(l).padding(horizontal = 16.dp, vertical = 8.dp)) { ChainStrip(store, chain) }
        }
        UndoToast(undo, { undo = null }, Modifier.align(Alignment.BottomCenter))
        if (store.large == null) SavedToast(store, Modifier.align(Alignment.BottomCenter))
    }
}

@Composable
private fun AddButton(k: RackKind, words: String, on: () -> Unit) {
    val l = look; val ink = l.kind(k.raw)
    Column(Modifier.widthIn(min = if (k == RackKind.Sound) 120.dp else 80.dp).heightIn(min = 76.dp).dashed(l.line2, 12.dp).press(on = on).clearAndSetSemantics { contentDescription = words; role = Role.Button; onClick { on(); true } }
        .padding(horizontal = 10.dp), Arrangement.spacedBy(4.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        Sym(Icons.Outlined.Add, 22.dp, ink); Say(k.title, Type.monoStrong, ink, lines = 1)
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun DeviceCard(store: RackStore, chain: RackChain, d: RackDevice, i: Int, shown: Boolean, show: () -> Unit, sounds: () -> Unit) {
    val l = look
    var menu by remember { mutableStateOf(false) }
    Box(Modifier.widthIn(min = 110.dp, max = 200.dp).heightIn(min = 76.dp).alpha(if (d.bypass) 0.55f else 1f)
        .card(l, if (shown && d.kind == "instrument") l.soundBack else l.raise, 12.dp, if (shown) l.kind(d.kind) else l.line, if (shown) 2.dp else 1.dp)
        .combinedClickable(remember { MutableInteractionSource() }, null, onClickLabel = "Shows its panel", onLongClickLabel = "More", onLongClick = { menu = true }, onClick = show)
        .semantics(mergeDescendants = true) { selected = shown; role = Role.Button }) {
        Column(Modifier.padding(horizontal = 12.dp, vertical = 10.dp), Arrangement.spacedBy(3.dp)) {
            Say(kindTitle(d.kind).uppercase(), Type.monoStrong, l.kind(d.kind))
            Say(d.name, Type.headline, decoration = if (d.bypass) TextDecoration.LineThrough else null)
            // (who made it stands under its name with its panel, below: StripCard)
        }
        PungMenu(menu, { menu = false }) { listOf(
            MenuItem("Sounds", Icons.AutoMirrored.Outlined.QueueMusic, on = sounds),
            MenuItem(if (d.bypass) "Switch on" else "Bypass", Icons.Outlined.PowerSettingsNew) { store.bypass(d, !d.bypass) }) +
            (if (i > 0) listOf(MenuItem("Move left", Icons.AutoMirrored.Outlined.ArrowBack) { store.move(d, i - 1) }) else emptyList()) +
            (if (i < chain.devices.size - 1) listOf(MenuItem("Move right", Icons.AutoMirrored.Outlined.ArrowForward) { store.move(d, i + 1) }) else emptyList()) +
            listOf(null, MenuItem("Remove", Icons.Outlined.DeleteOutline, warn = true) { store.remove(d) }) }
    }
}

/** an instrument's strips in its chain: its name, the sound it has (a press: its sounds), Panel | Sounds, the strips */
@Composable
private fun StripCard(store: RackStore, d: RackDevice, module: RackModule?, enlarge: (() -> Unit)?, sounds: Boolean, setSounds: (Boolean) -> Unit, undo: (StripUndo) -> Unit) {
    val l = look
    Column(Modifier.fillMaxWidth().card(l).padding(12.dp), Arrangement.spacedBy(10.dp)) {
        BoxWithConstraints {
            val phone = maxWidth < 520.dp
            val head: @Composable RowScope.() -> Unit = {
                // (both names whole, in as many lines as they need, as on an iPad: a sound is known by its name)
                Say(d.name, Type.title2, lines = 3, modifier = Modifier.weight(1f, false))
                if (!d.sound.isNullOrEmpty()) Row(Modifier.weight(1f, false).heightIn(min = 44.dp).press("Shows its sounds") { setSounds(!sounds) }.clearAndSetSemantics { contentDescription = "${d.sound}, the sound it has"; role = Role.Button; onClick { setSounds(!sounds); true } }
                    .padding(vertical = 4.dp).background(l.raise, RoundedCornerShape(18.dp)).heightIn(min = 36.dp).padding(horizontal = 13.dp, vertical = 5.dp), Arrangement.spacedBy(7.dp), Alignment.CenterVertically) {
                    Box(Modifier.size(7.dp).background(l.live, CircleShape)); Say(d.sound, Type.subheadline.weight(600), modifier = Modifier.weight(1f, false), lines = 3); Sym(Icons.AutoMirrored.Outlined.KeyboardArrowRight, 16.dp, l.muted)
                }
            }
            val keep: @Composable () -> Unit = { SaveSound(store, d) { setSounds(false) } }
            val pick: @Composable (Modifier) -> Unit = { Segmented(listOf(false, true), sounds, { if (it) "Sounds" else "Panel" }, it, setSounds) }
            if (phone) Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Row(Modifier.weight(1f), Arrangement.spacedBy(12.dp), Alignment.CenterVertically, head)
                    if (enlarge != null) PressButton(null, Icons.Outlined.OpenInFull, height = 36.dp, said = "Show ${d.name} large", on = enlarge)
                }
                CreditLine(module)
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) { pick(Modifier.weight(1f)); keep() }
            }
            else Column {
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Row(Modifier.weight(1f), Arrangement.spacedBy(12.dp), Alignment.CenterVertically, head); keep(); pick(Modifier.width(200.dp))
                }
                CreditLine(module)
            }
        }
        if (d.n >= 0) key(d.n) { PanelView(d.n, sounds, d.name, d.module, undo) }
        else Row(Modifier.fillMaxWidth().aspectRatio(6f).background(l.raise, RoundedCornerShape(12.dp)), Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally), Alignment.CenterVertically) { PungWait(); Say("Waking ${d.name}…", Type.body, l.muted) }
    }
}

/** Save, in one press, whatever stands there now, the panel or a sound tried in the list (which is then the sound it has) */
@Composable
private fun SaveSound(store: RackStore, d: RackDevice, panel: () -> Unit) {
    val haptic = androidx.compose.ui.platform.LocalHapticFeedback.current
    PressButton("Save sound", height = 36.dp, enabled = d.n >= 0) {
        haptic.performHapticFeedback(androidx.compose.ui.hapticfeedback.HapticFeedbackType.TextHandleMove)
        store.saveSound(d.n, done = panel)
    }
}

/**
 * an instrument over the whole screen, turned on its side: at a phone's width a panel is as wide as a thumb is long, on
 * its side its controls are a finger wide. Its own web view, of the same device: what is turned here is turned there.
 */
@Composable
fun LargePanel(store: RackStore, d: RackDevice, close: () -> Unit) {
    val l = look; val act = LocalContext.current as? android.app.Activity
    var sounds by remember { mutableStateOf(false) }
    var undo by remember { mutableStateOf<StripUndo?>(null) }
    DisposableEffect(d.id) {
        val was = act?.requestedOrientation
        act?.requestedOrientation = android.content.pm.ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
        onDispose { if (was != null) act.requestedOrientation = was }
    }
    androidx.compose.ui.window.Dialog(close, androidx.compose.ui.window.DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Box(Modifier.fillMaxSize().background(l.ground).windowInsetsPadding(WindowInsets.safeDrawing)) {
            Column(Modifier.fillMaxSize()) {
                Row(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                    Say(d.name, Type.headline.weight(800), modifier = Modifier.weight(1f).semantics { heading() }, lines = 1)
                    SaveSound(store, d) { sounds = false }
                    Segmented(listOf(false, true), sounds, { if (it) "Sounds" else "Panel" }, Modifier.width(220.dp)) { sounds = it }
                    PressButton(null, Icons.Outlined.CloseFullscreen, height = 36.dp, said = "Back to the chain", on = close)
                }
                Box(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 12.dp, vertical = 6.dp)) { if (d.n >= 0) PanelView(d.n, sounds, d.name, d.module) { undo = it } }
            }
            UndoToast(undo, { undo = null }, Modifier.align(Alignment.BottomCenter))
            SavedToast(store, Modifier.align(Alignment.BottomCenter))
        }
    }
}

// ---- a chain's level ----

/** its level, pan, meter, mute and solo: one row where it has its room at a usual type size, else on lines of their own */
@Composable
private fun ChainStrip(store: RackStore, chain: RackChain) = BoxWithConstraints(Modifier.fillMaxWidth()) {
    val l = look
    val wide = maxWidth >= 720.dp && LocalDensity.current.fontScale <= 1.15f
    var gain by remember(chain.gainDb) { mutableDoubleStateOf(chain.gainDb) }
    var pan by remember(chain.pan) { mutableDoubleStateOf(chain.pan) }
    val meter: @Composable () -> Unit = { RackMeter(if (wide) 34.dp else 28.dp, level = { if (chain.mute) 0.0 else store.levels[chain.id] ?: 0.0 }) }
    val level: @Composable (Modifier) -> Unit = { m ->
        Row(m, Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
            DetentSlider(chain.gainDb, -60.0, 12.0, 0.0, "${chain.name} level", RackText::db, Modifier.weight(1f), { gain = it }) { store.set(chain.id, "gain_db" to it) }
            Say(RackText.db(gain), Type.mono, modifier = Modifier.widthIn(min = 60.dp), lines = 1)
        }
    }
    val pans: @Composable (Modifier) -> Unit = { m ->
        Row(m, Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
            Say("Pan", Type.subheadline, l.muted)
            DetentSlider(chain.pan, -1.0, 1.0, 0.0, "${chain.name} pan", RackText::pan, if (wide) Modifier.width(120.dp) else Modifier.weight(1f), { pan = it }) { store.set(chain.id, "pan" to it) }
            Say(RackText.pan(pan), Type.mono, modifier = Modifier.widthIn(min = 30.dp), lines = 1)
        }
    }
    val switches: @Composable () -> Unit = {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            RackSwitch("M", "Mute ${chain.name}", chain.mute) { store.set(chain.id, "mute" to it) }
            RackSwitch("S", "Solo ${chain.name}", chain.solo, fill = l.live, ink = l.onLive) { store.set(chain.id, "solo" to it) }
        }
    }
    if (wide) Row(horizontalArrangement = Arrangement.spacedBy(14.dp), verticalAlignment = Alignment.CenterVertically) { Say("Level", Type.subheadline, l.muted); level(Modifier.weight(1f)); pans(Modifier); meter(); switches() }
    else Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) { Say("Level", Type.subheadline, l.muted, Modifier.weight(1f)); meter(); switches() }
        level(Modifier.fillMaxWidth()); pans(Modifier.fillMaxWidth())
    }
}

@Composable
fun MasterRow(store: RackStore, master: RackChain) {
    val l = look
    var gain by remember(master.gainDb) { mutableDoubleStateOf(master.gainDb) }
    Column(Modifier.padding(20.dp), Arrangement.spacedBy(12.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(14.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) { Say(RackText.db(gain), Type.title3); Say(if (master.limiter == true) "limiter on" else "limiter off", Type.mono, l.muted) }
            RackMeter(34.dp) { store.masterLevel }
            RackSwitch("Limiter", "Limiter on the master", master.limiter == true) { store.setMaster("limiter" to it) }
        }
        DetentSlider(master.gainDb, -60.0, 12.0, 0.0, "Master level", RackText::db, Modifier.fillMaxWidth(), { gain = it }) { store.setMaster("gain_db" to it) }
    }
}
