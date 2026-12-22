// The Rack overview ("Units": ios/shared/Rack/RackOverview.swift, measure for measure). Every chain at once, while you
// play: each one a unit in the rack, read left to right as the sound flows. Auto density picks the largest size at which
// every chain fits the window. Everything moving comes from Pung (RackStore), nothing is made up here.
package live.pung.android.rack

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculateZoom
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.outlined.VolumeOff
import androidx.compose.material.icons.automirrored.outlined.VolumeUp
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.ArrowCircleRight
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.Headphones
import androidx.compose.material.icons.outlined.Hub
import androidx.compose.material.icons.outlined.LibraryAdd
import androidx.compose.material.icons.outlined.Piano
import androidx.compose.material.icons.outlined.SaveAlt
import androidx.compose.material.icons.outlined.ViewAgenda
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.SubcomposeLayout
import androidx.compose.ui.layout.layoutId
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex

enum class RackMode(val title: String) { Rack("Rack"), Keys("Keys"), Chain("Chain") }
enum class RackDensity(val title: String, val short: String) { Auto("Auto", "Auto"), Large("Large", "L"), Medium("Medium", "M"), Small("Small", "S"), Compact("One line", "1") }
enum class UnitLayout { Tall, Large, Medium, Double, Single }

/** what the sheet adds: a device into a chain, or (no chain) a new chain with an instrument */
data class AddTarget(val chain: Int?, val kind: RackKind)

// ---- the bar ----

/** the first of these that fits its width as it wants to be (the iPad's ViewThatFits) */
@Composable
private fun FirstThatFits(modifier: Modifier, vararg ways: @Composable () -> Unit) = SubcomposeLayout(modifier) { c ->
    val m = ways.indices.firstNotNullOf { i -> subcompose(i, ways[i]).first().takeIf { i == ways.lastIndex || it.maxIntrinsicWidth(Constraints.Infinity) <= c.maxWidth } }
    val p = m.measure(c.copy(minWidth = c.maxWidth, minHeight = 0))
    layout(p.width, maxOf(p.height, c.minHeight)) { p.place(0, (maxOf(p.height, c.minHeight) - p.height) / 2) }
}

@Composable
fun RackBar(store: RackStore, mode: RackMode, setMode: (RackMode) -> Unit, density: RackDensity, setDensity: (RackDensity) -> Unit,
            add: () -> Unit, keep: () -> Unit, playKeys: Boolean?, setPlayKeys: (Boolean) -> Unit) {
    val l = look
    val bar: @Composable (Boolean, Boolean) -> Unit = { wide, words -> BarRow(store, wide, words, mode, setMode, density, setDensity, add, keep, playKeys, setPlayKeys) }
    Box(Modifier.fillMaxWidth().background(l.panel).drawBehind { drawRect(l.line, Offset(0f, size.height - 1.dp.toPx()), Size(size.width, 1.dp.toPx())) }
        .padding(horizontal = 16.dp, vertical = 4.dp).heightIn(min = 48.dp)) {
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            // (a phone upright: the name and what acts on one line, the three views under it)
            if (maxWidth < 560.dp) Column {
                BarRow(store, false, false, mode, null, density, setDensity, add, keep, playKeys, setPlayKeys)
                Segmented(RackMode.entries, mode, { it.title }, Modifier.fillMaxWidth(), setMode)
            } else FirstThatFits(Modifier.fillMaxWidth().heightIn(min = 48.dp), { bar(true, true) }, { bar(false, true) }, { bar(false, false) })
        }
    }
}

@Composable
private fun BarRow(store: RackStore, wide: Boolean, words: Boolean, mode: RackMode, setMode: ((RackMode) -> Unit)?, density: RackDensity, setDensity: (RackDensity) -> Unit,
                   add: () -> Unit, keep: () -> Unit, playKeys: Boolean?, setPlayKeys: (Boolean) -> Unit) {
    val l = look
    var master by remember { mutableStateOf(false) }
    val name = store.doc?.name?.ifEmpty { null } ?: "Pung Rack"
    val n = store.chains.size
    val count = "$n chain${if (n == 1) "" else "s"}"
    Row(horizontalArrangement = Arrangement.spacedBy(if (wide) 12.dp else 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.then(if (setMode == null) Modifier.weight(1f) else Modifier.widthIn(min = 110.dp, max = 260.dp))
            .clearAndSetSemantics { contentDescription = name; stateDescription = count; heading() }) {
            Say(name, if (wide) Type.title3.weight(800) else Type.headline.weight(800), lines = if (name.length > 16) 2 else 1)
            if (wide) Say(count, Type.mono, l.muted, lines = 1)
        }
        if (setMode != null) {
            Spacer(Modifier.weight(1f))
            Segmented(RackMode.entries, mode, { it.title }, Modifier.width(if (wide) 260.dp else 196.dp), setMode)
            Spacer(Modifier.weight(1f))
        }
        if (mode == RackMode.Rack) DensityMenu(density, wide, setDensity)
        val tempo = store.doc?.tempo
        if (wide && tempo != null) Say(RackText.bpm(tempo), Type.mono, l.muted, lines = 1)
        if (wide) {
            Say("MASTER", Type.monoStrong, l.muted, Modifier.clearAndSetSemantics { }, lines = 1)
            Box(Modifier.width(110.dp).height(44.dp).press { master = true }.clearAndSetSemantics { }, Alignment.Center) { RackHMeter(Modifier.fillMaxWidth()) { store.masterLevel } }
        }
        val db = RackText.db(store.doc?.master?.gainDb ?: 0.0)
        Box(Modifier.defaultMinSize(44.dp, 44.dp).press("Its level and limiter") { master = true }.clearAndSetSemantics { contentDescription = "Master, level $db"; role = Role.Button; onClick { master = true; true } },
            Alignment.Center) { Say(db, Type.mono, lines = 1) }
        if (playKeys != null) PressButton(null, Icons.Outlined.Piano, tint = if (playKeys) l.sound else l.fg, height = 36.dp,
            said = if (playKeys) "Hide the keyboard" else "Show the keyboard") { setPlayKeys(!playKeys) }
        PressButton(if (wide) "Save" else null, Icons.Outlined.SaveAlt, height = 36.dp, said = "Save the rack", on = keep)
        PressButton(if (words) "Chain" else null, Icons.Outlined.Add, kind = Look3.Strong, height = 36.dp, said = "New chain", on = add)
    }
    val m = store.doc?.master
    if (master && m != null) PungSheet("Master", { master = false }) {
        MasterRow(store, m)
    }
}

@Composable
private fun DensityMenu(density: RackDensity, wide: Boolean, choose: (RackDensity) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        PressButton(if (wide) density.short else null, Icons.Outlined.ViewAgenda, kind = Look3.Plain, tint = look.sound, said = "Density, ${density.title}") { open = true }
        PungMenu(open, { open = false }) { RackDensity.entries.map { d -> MenuItem(d.title, checked = d == density) { choose(d) } } }
    }
}

// ---- a path longer than its place ----

/**
 * a chain's path: the Sound's tile (layoutId "sound") gives way first, down to what still reads; what does not fit even
 * then scrolls sideways, its edge fading where there is more.
 */
@Composable
internal fun PathScroller(modifier: Modifier = Modifier, content: @Composable () -> Unit) = BoxWithConstraints(modifier) {
    val room = constraints.maxWidth
    val s = rememberScrollState()
    Box(Modifier.fillMaxWidth().graphicsLayer { compositingStrategy = if (s.maxValue > 0) CompositingStrategy.Offscreen else CompositingStrategy.Auto }.drawWithContent {
        drawContent()
        if (s.maxValue <= 0) return@drawWithContent
        val f = 24.dp.toPx()
        if (s.value > 2) drawRect(Brush.horizontalGradient(listOf(Color.Transparent, Color.Black), 0f, f), size = Size(f, size.height), blendMode = BlendMode.DstIn)
        if (s.value < s.maxValue - 2) drawRect(Brush.horizontalGradient(listOf(Color.Black, Color.Transparent), size.width - f, size.width), Offset(size.width - f, 0f), Size(f, size.height), blendMode = BlendMode.DstIn)
    }.horizontalScroll(s, s.maxValue > 0)) {
        Layout(content) { ms, c ->
            val gap = 6.dp.roundToPx()
            val loose = Constraints(maxHeight = c.maxHeight)
            val rest = ms.map { if (it.layoutId == "sound") null else it.measure(loose) }
            val used = rest.sumOf { it?.width ?: 0 } + gap * (ms.size - 1).coerceAtLeast(0)
            val ps = ms.mapIndexed { i, m -> rest[i] ?: m.measure(loose.copy(maxWidth = maxOf(room - used, 266.dp.roundToPx()))) }
            val h = ps.maxOfOrNull { it.height } ?: 0
            layout(ps.sumOf { it.width } + gap * (ps.size - 1).coerceAtLeast(0), h) { var x = 0; for (p in ps) { p.placeRelative(x, (h - p.height) / 2); x += p.width + gap } }
        }
    }
}

// ---- the overview ----

private val PAD = 12.dp
private fun gapOf(d: UnitLayout) = when (d) { UnitLayout.Single -> 0.dp; UnitLayout.Double -> 4.dp; UnitLayout.Medium -> 6.dp; else -> 8.dp }

/** Auto: the largest layout at which every chain fits the height the window gives, each unit as high as its share */
internal fun planUnits(density: RackDensity, chains: Int, height: Dp, narrow: Boolean): Pair<UnitLayout, Dp> {
    when (density) {
        RackDensity.Large -> return if (narrow) UnitLayout.Tall to 260.dp else UnitLayout.Large to 166.dp
        RackDensity.Medium -> return UnitLayout.Medium to 96.dp
        RackDensity.Small -> return UnitLayout.Double to 64.dp
        RackDensity.Compact -> return UnitLayout.Single to 44.dp
        RackDensity.Auto -> {}
    }
    val n = maxOf(1, chains); val room = height - PAD * 2
    fun share(d: UnitLayout) = (room - gapOf(d) * (n - 1)) / n
    // (narrow, the path on a line of its own as soon as there is the height: beside the name it is cut off)
    if (share(UnitLayout.Tall) >= if (narrow) 190.dp else 230.dp) return UnitLayout.Tall to minOf(share(UnitLayout.Tall), 320.dp)
    if (!narrow && share(UnitLayout.Large) >= 150.dp) return UnitLayout.Large to minOf(share(UnitLayout.Large), 200.dp)
    if (share(UnitLayout.Medium) >= 80.dp) return UnitLayout.Medium to minOf(share(UnitLayout.Medium), 140.dp)
    if (share(UnitLayout.Double) >= 56.dp) return UnitLayout.Double to minOf(share(UnitLayout.Double), 76.dp)
    return UnitLayout.Single to 44.dp
}

@Composable
fun RackOverview(store: RackStore, density: RackDensity, setDensity: (RackDensity) -> Unit, open: (Int) -> Unit, adding: (AddTarget) -> Unit,
                 settings: (RackChain) -> Unit, modifier: Modifier = Modifier) = BoxWithConstraints(modifier.fillMaxWidth().background(look.ground)) {
    val chains = store.chains
    if (chains.isEmpty() || (chains.size == 1 && chains[0].devices.isEmpty())) { RackEmpty(store, chains.firstOrNull(), adding); return@BoxWithConstraints }
    val narrow = maxWidth < 900.dp; val phone = maxWidth < 600.dp
    val (d, h) = planUnits(density, chains.size, maxHeight, narrow)
    val haptic = LocalHapticFeedback.current
    val list = rememberLazyListState()
    var carried by remember { mutableStateOf<Int?>(null) }   // the chain under the finger, and how far it is carried
    var by by remember { mutableFloatStateOf(0f) }
    fun target(): Int? {
        val it = list.layoutInfo.visibleItemsInfo.firstOrNull { it.key == carried } ?: return null
        val mid = it.offset + it.size / 2 + by
        return list.layoutInfo.visibleItemsInfo.firstOrNull { o -> mid >= o.offset && mid < o.offset + o.size }?.index?.takeIf { i -> i != it.index }
    }
    val onto = target()
    LaunchedEffect(onto) { if (onto != null) haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove) }
    LaunchedEffect(store.selection) {
        val i = chains.indexOfFirst { it.id == store.selection }
        val v = list.layoutInfo.visibleItemsInfo.firstOrNull { it.index == i }
        if (i >= 0 && (v == null || v.offset < 0 || v.offset + v.size > list.layoutInfo.viewportEndOffset)) list.animateScrollToItem(i)
    }
    val nowDensity by rememberUpdatedState(d); val set by rememberUpdatedState(setDensity)
    LazyColumn(Modifier.fillMaxSize().pointerInput(Unit) {
        // a pinch is the density: out for larger units, in for smaller ones, each pinch one step
        awaitEachGesture {
            awaitFirstDown(false, PointerEventPass.Initial)
            var zoom = 1f; var did = false
            do {
                val e = awaitPointerEvent(PointerEventPass.Initial)
                if (e.changes.count { it.pressed } >= 2) {
                    zoom *= e.calculateZoom()
                    e.changes.forEach { it.consume() }
                    val step = if (zoom > 1.18f) 1 else if (zoom < 0.85f) -1 else 0
                    if (!did && step != 0) {
                        did = true
                        val order = listOf(RackDensity.Compact, RackDensity.Small, RackDensity.Medium, RackDensity.Large)
                        val at = when (nowDensity) { UnitLayout.Single -> 0; UnitLayout.Double -> 1; UnitLayout.Medium -> 2; else -> 3 }
                        val to = (at + step).coerceIn(0, 3)
                        if (to != at) { set(order[to]); haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove) }
                    }
                }
            } while (e.changes.any { it.pressed })
        }
    }, list, PaddingValues(horizontal = if (phone) 8.dp else 16.dp, vertical = PAD), verticalArrangement = Arrangement.spacedBy(gapOf(d))) {
        itemsIndexed(chains, { _, c -> c.id }) { i, c ->
            val mine = carried == c.id
            // (carried by the holes at its left edge, or held anywhere for its menu)
            RackUnit(store, c, i, d, h, narrow, phone, store.selection == c.id || mine, onto == i, { open(c.id) }, adding, { settings(c) },
                Modifier.zIndex(if (mine) 1f else 0f).graphicsLayer { translationY = if (mine) by else 0f; if (mine) { alpha = 0.92f; shadowElevation = 16f } },
                Modifier.pointerInput(c.id) {
                    detectDragGesturesAfterLongPress(
                        onDragStart = { carried = c.id; by = 0f; haptic.performHapticFeedback(HapticFeedbackType.LongPress) },
                        onDrag = { p, o -> p.consume(); by += o.y },
                        onDragCancel = { carried = null; by = 0f },
                        onDragEnd = { target()?.let { store.move(c.id, it) }; carried = null; by = 0f })
                })
        }
    }
}

// ---- a unit ----

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun RackUnit(store: RackStore, chain: RackChain, index: Int, layout: UnitLayout, height: Dp, narrow: Boolean, phone: Boolean, selected: Boolean, targeted: Boolean,
                     open: () -> Unit, adding: (AddTarget) -> Unit, settings: () -> Unit, modifier: Modifier, carry: Modifier) {
    val l = look
    val hue = l.hue(index)
    val silent = chain.mute || (!chain.solo && store.chains.any { it.solo })
    var menu by remember { mutableStateOf(false) }
    val keys by remember(chain.id) { derivedStateOf { store.heldKeys[chain.id] ?: emptyList() } }
    val level = { if (chain.mute) 0.0 else store.levels[chain.id] ?: 0.0 }
    val shape = RoundedCornerShape(if (layout == UnitLayout.Single) 0.dp else 12.dp)
    val dimmed = Modifier.alpha(if (silent) 0.45f else 1f)
    var gain by remember(chain.gainDb) { mutableDoubleStateOf(chain.gainDb) }
    val spoken = buildString {
        append("${chain.name}, ${RackText.zone(chain)}, ")
        append(if (chain.devices.isEmpty()) "no instrument yet" else chain.devices.joinToString { it.name })
        if (chain.mute) append(", muted"); if (chain.solo) append(", solo")
        if (keys.isNotEmpty()) append(", ${keys.size} key${if (keys.size == 1) "" else "s"} held")
    }
    val after = AddTarget(chain.id, if (chain.instrument == null) RackKind.Sound else RackKind.Audio)
    fun into(d: RackDevice) { store.wanted = d.id; open() }

    val number: @Composable () -> Unit = { Say(String.format(java.util.Locale.ROOT, "%02d", index + 1), Type.mono.weight(500), l.soft, lines = 1) }
    val channel: @Composable () -> Unit = {
        Say(if (chain.channel < 0) "ANY CH" else "CH ${chain.channel + 1}", Type.mono.weight(500), l.soft, Modifier.background(l.raise2, RoundedCornerShape(5.dp)).padding(horizontal = 6.dp, vertical = 2.dp), lines = 1)
    }
    val zone: @Composable () -> Unit = { Say(RackText.keys(chain.keyLo, chain.keyHi), Type.mono, l.muted, lines = 1) }
    val opens: @Composable () -> Unit = {
        Box(Modifier.size(36.dp, 44.dp).press(on = open), Alignment.Center) { Sym(Icons.AutoMirrored.Outlined.KeyboardArrowRight, 22.dp, l.soft) }
    }
    val switches: @Composable () -> Unit = {
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            RackSwitch("M", "Mute ${chain.name}", chain.mute, low = layout == UnitLayout.Single) { store.set(chain.id, "mute" to it) }
            RackSwitch("S", "Solo ${chain.name}", chain.solo, fill = l.live, ink = l.onLive, low = layout == UnitLayout.Single) { store.set(chain.id, "solo" to it) }
        }
    }
    val chips: @Composable (Modifier) -> Unit = { m ->
        Row(m, Arrangement.spacedBy(6.dp), Alignment.CenterVertically) {
            if (chain.devices.isEmpty()) Say("No instrument yet", Type.subheadline, l.muted, lines = 1)
            chain.devices.forEachIndexed { i, d ->
                if (i > 0) Say("›", Type.body, l.muted)
                KindDot(d.kind)
                val s = d.kind == "instrument"
                Say(d.name, Type.subheadline.weight(if (s) 600 else 400), if (s) l.fg else l.soft, Modifier.weight(1f, false), 1, if (d.bypass) TextDecoration.LineThrough else null)
            }
        }
    }
    /** what leaves it: the meter, the level (a fader where there is room), mute, solo, the way in */
    val controls: @Composable (Boolean, Modifier) -> Unit = { full, m ->
        Column(m.padding(horizontal = 10.dp, vertical = 4.dp), Arrangement.spacedBy(if (full) 6.dp else 4.dp), Alignment.End) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                RackMeter(if (full) 40.dp else 28.dp, level = level)
                Box(Modifier.widthIn(min = 52.dp), Alignment.CenterEnd) { Say(RackText.db(gain), Type.mono, lines = 1) }
                switches(); opens()
            }
            if (full) DetentSlider(chain.gainDb, -60.0, 12.0, 0.0, "${chain.name} level", RackText::db, Modifier.fillMaxWidth(), { gain = it }) { store.set(chain.id, "gain_db" to it) }
        }
    }
    /** which keys reach it: its number, name, channel, zone with the keys held, how many */
    val ident: @Composable (Boolean, Modifier) -> Unit = { compact, m ->
        Column(m.padding(horizontal = 14.dp, vertical = if (compact) 6.dp else 10.dp), Arrangement.spacedBy(if (compact) 4.dp else 6.dp)) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) { number(); Say(chain.name, if (compact) Type.headline else Type.title3.weight(700), lines = if (compact) 1 else 2) }
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) { channel(); zone() }
            ZoneStrip(chain.keyLo, chain.keyHi, { keys }, hue, Modifier.fillMaxWidth().height(if (compact) 8.dp else 12.dp))
            if (!compact) Say(if (keys.isEmpty()) " " else "${keys.size} key${if (keys.size == 1) "" else "s"} held", Type.caption, l.live, lines = 1)
        }
    }
    val path: @Composable (Dp, Modifier) -> Unit = { hh, m -> PathScroller(m.then(dimmed)) { UnitPath(store, chain, hh, narrow, adding, after, ::into) } }

    val body: @Composable () -> Unit = {
        when (layout) {
            UnitLayout.Tall -> Row(Modifier.height(height)) {
                Rail(carry)
                Column {
                    if (phone) {
                        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { ident(true, Modifier.weight(1f)); controls(false, Modifier) }
                    } else Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) { ident(false, Modifier.weight(1f)); controls(true, Modifier.width(IntrinsicSize.Min).widthIn(min = 250.dp)) }
                    path(maxOf(70.dp, height - if (phone) 90.dp else 124.dp), Modifier.weight(1f).padding(horizontal = 14.dp))
                }
            }
            UnitLayout.Large -> Row(Modifier.height(height), verticalAlignment = Alignment.CenterVertically) {
                Rail(carry); ident(false, Modifier.width(230.dp)); path(height - 36.dp, Modifier.weight(1f)); controls(true, Modifier.width(IntrinsicSize.Min).widthIn(min = 250.dp))
            }
            UnitLayout.Medium -> Row(Modifier.height(height), verticalAlignment = Alignment.CenterVertically) {
                Rail(carry)
                if (phone) Column(Modifier.weight(1f).padding(start = 12.dp, end = 2.dp), Arrangement.spacedBy(3.dp)) {
                    // (the whole width for what it plays: beside the controls the names were a letter each)
                    Row(verticalAlignment = Alignment.CenterVertically) { Say(chain.name, Type.headline, modifier = Modifier.weight(1f), lines = 1); controls(false, Modifier) }
                    chips(dimmed.padding(end = 12.dp))
                    ZoneStrip(chain.keyLo, chain.keyHi, { keys }, hue, Modifier.fillMaxWidth().padding(end = 12.dp).height(8.dp))
                } else { ident(true, Modifier.width(if (narrow) 190.dp else 220.dp)); path(height - 20.dp, Modifier.weight(1f)); controls(false, Modifier) }
            }
            UnitLayout.Double -> Row(Modifier.height(height).padding(start = 14.dp, end = 4.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                Column(Modifier.weight(1f), Arrangement.spacedBy(5.dp)) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) { number(); Say(chain.name, Type.headline, lines = 1); chips(dimmed.weight(1f)) }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                        channel(); zone()
                        ZoneStrip(chain.keyLo, chain.keyHi, { keys }, hue, (if (phone) Modifier.weight(1f) else Modifier.width(if (narrow) 110.dp else 180.dp)).height(8.dp))
                    }
                }
                chain.instrument?.let { s -> if (!narrow) RackPicture(s.module, dimmed.width(minOf(300.dp, (height - 16.dp) * 6)).press(on = open)) }
                RackMeter(maxOf(24.dp, height - 30.dp), level = level)
                if (!phone) Box(Modifier.widthIn(min = 48.dp), Alignment.CenterEnd) { Say(RackText.db(gain), Type.mono, lines = 1) }
                switches(); opens()
            }
            UnitLayout.Single -> Row(Modifier.heightIn(min = 44.dp).padding(start = 12.dp, end = 4.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                number()
                Box(Modifier.size(7.dp).background(if (keys.isEmpty()) l.line2 else hue, CircleShape))
                Say(chain.name, Type.subheadline.weight(600), modifier = Modifier.width(if (narrow) 90.dp else 120.dp), lines = 1)
                if (phone) Spacer(Modifier.weight(1f)) else chips(dimmed.weight(1f))
                if (!narrow) Say(RackText.zone(chain), Type.mono, l.muted, lines = 1)
                RackHMeter(Modifier.width(if (narrow) 50.dp else 90.dp), level)
                switches(); opens()
            }
        }
    }

    Box(modifier.fillMaxWidth().drawBehind {
        if (targeted) drawRect(l.sound, Offset(0f, -5.dp.toPx()), Size(size.width, 3.dp.toPx()))   // (where it lands)
    }.clip(shape).background(l.panel).then(
        if (layout == UnitLayout.Single && !selected && !targeted) Modifier.drawWithContent { drawContent(); drawRect(l.line, Offset(0f, size.height - 1.dp.toPx()), Size(size.width, 1.dp.toPx())) }
        else Modifier.border(if (selected || targeted) 2.dp else 1.dp, if (selected || targeted) l.sound else l.line, shape))
        .combinedClickable(remember { MutableInteractionSource() }, null, onLongClick = { menu = true }, onClick = { store.selection = chain.id })
        .clearAndSetSemantics {   // one element for TalkBack, with what a hand does on it as its actions
            contentDescription = spoken; stateDescription = "level ${RackText.db(chain.gainDb)}"; this.selected = selected; role = Role.Button
            onClick("Open the chain") { open(); true }
            customActions = listOfNotNull(
                CustomAccessibilityAction(if (chain.mute) "Unmute" else "Mute") { store.set(chain.id, "mute" to !chain.mute); true },
                CustomAccessibilityAction(if (chain.solo) "Unsolo" else "Solo") { store.set(chain.id, "solo" to !chain.solo); true },
                CustomAccessibilityAction("Louder") { store.set(chain.id, "gain_db" to (chain.gainDb + 1).coerceIn(-60.0, 12.0)); true },
                CustomAccessibilityAction("Softer") { store.set(chain.id, "gain_db" to (chain.gainDb - 1).coerceIn(-60.0, 12.0)); true },
                CustomAccessibilityAction("Add a MIDI FX") { adding(AddTarget(chain.id, RackKind.Midi)); true },
                CustomAccessibilityAction(if (chain.instrument == null) "Choose a Sound" else "Add an Audio FX") { adding(after); true },
                if (index > 0) CustomAccessibilityAction("Move up") { store.move(chain.id, index - 1); true } else null,
                if (index < store.chains.size - 1) CustomAccessibilityAction("Move down") { store.move(chain.id, index + 1); true } else null,
                CustomAccessibilityAction("More") { menu = true; true })
        }) {
        body()
        PungMenu(menu, { menu = false }) { listOf(MenuItem("Open", Icons.Outlined.ArrowCircleRight, on = open)) + chainMenu(store, chain, settings) }
    }
}

/** what a chain's menu holds, in the overview and in the list of chains */
internal fun chainMenu(store: RackStore, c: RackChain, settings: () -> Unit): List<MenuItem?> = listOf(
    MenuItem("Channel & keys", Icons.Outlined.Piano, on = settings),
    MenuItem(if (c.mute) "Unmute" else "Mute", if (c.mute) Icons.AutoMirrored.Outlined.VolumeUp else Icons.AutoMirrored.Outlined.VolumeOff) { store.set(c.id, "mute" to !c.mute) },
    MenuItem(if (c.solo) "Unsolo" else "Solo", Icons.Outlined.Headphones) { store.set(c.id, "solo" to !c.solo) },
    MenuItem("Duplicate", Icons.Outlined.LibraryAdd) { store.duplicate(c.id) }, null,
    MenuItem("Delete", Icons.Outlined.DeleteOutline, warn = true) { store.delete(c.id) })

/** MIDI FX › Sound › Audio FX, in the order of the sound; a quiet + where a MIDI FX and where an Audio FX would go */
@Composable
private fun UnitPath(store: RackStore, chain: RackChain, height: Dp, narrow: Boolean, adding: (AddTarget) -> Unit, after: AddTarget, into: (RackDevice) -> Unit) {
    val l = look
    val midi = chain.devices.filter { it.kind == "midi_fx" }; val audio = chain.devices.filter { it.kind == "audio_fx" }
    val tile = if (height >= 90.dp) height - 16.dp else minOf(height, 56.dp)
    val full = height >= 90.dp
    val arrow: @Composable () -> Unit = { Sym(Icons.AutoMirrored.Outlined.KeyboardArrowRight, 16.dp, l.muted) }
    val plus: @Composable (RackKind) -> Unit = { k ->
        Box(Modifier.size(44.dp, maxOf(44.dp, tile)).dashed(l.line2, 10.dp, 1.dp, 4.dp).press { adding(AddTarget(chain.id, k)) }, Alignment.Center) { Sym(Icons.Outlined.Add, 20.dp, l.kind(k.raw)) }
    }
    val fx: @Composable (RackDevice) -> Unit = { d ->
        Column(Modifier.width(IntrinsicSize.Max).widthIn(96.dp, if (narrow) 108.dp else 128.dp).height(if (full) tile else 52.dp).alpha(if (d.bypass) 0.55f else 1f).card(l, l.raise, 10.dp).press { into(d) }
            .padding(horizontal = 10.dp, vertical = 6.dp), Arrangement.spacedBy(3.dp, Alignment.CenterVertically)) {
            if (full) Say(kindTitle(d.kind).uppercase(), Type.monoStrong, l.kind(d.kind), lines = 1)
            Row(horizontalArrangement = Arrangement.spacedBy(5.dp), verticalAlignment = Alignment.CenterVertically) {
                KindDot(d.kind); Say(d.name, Type.subheadline.weight(500), lines = 2, decoration = if (d.bypass) TextDecoration.LineThrough else null)
            }
            if (full) store.maker(d.module)?.let { Say(it, Type.caption, l.muted, lines = 2) }
        }
    }
    if (chain.instrument != null) plus(RackKind.Midi)
    for (d in midi) key(d.id) { fx(d) }
    if (midi.isNotEmpty()) arrow()
    val s = chain.instrument
    if (s != null) SoundTile(s, store.maker(s.module), height, tile, full, Modifier.layoutId("sound").press { into(s) })
    else Row(Modifier.widthIn(min = 220.dp).height(minOf(height, 56.dp)).dashed(l.line2, 10.dp).press { adding(after) }.padding(horizontal = 24.dp), Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally), Alignment.CenterVertically) {
        Sym(Icons.Outlined.Add, 18.dp); Say("Choose a Sound", Type.subheadline.weight(600), lines = 1)
    }
    if (audio.isNotEmpty()) arrow()
    for (d in audio) key(d.id) { fx(d) }
    if (s != null) plus(RackKind.Audio)
}

@Composable
private fun SoundTile(d: RackDevice, maker: String?, height: Dp, tile: Dp, full: Boolean, modifier: Modifier) {
    val l = look
    Row(modifier.height(if (full) tile else 52.dp).alpha(if (d.bypass) 0.55f else 1f).card(l, l.raise, 10.dp).padding(8.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
        if (height >= 60.dp) {
            val most = minOf(if (height >= 150.dp) 620.dp else 320.dp, (height - 20.dp) * 6 * (if (height >= 150.dp) 0.75f else if (height >= 120.dp) 0.42f else 0.62f))
            RackPicture(d.module, Modifier.weight(1f, false).widthIn(max = maxOf(150.dp, most)))
        }
        Column(Modifier.widthIn(90.dp, 190.dp), Arrangement.spacedBy(2.dp)) {
            if (full) Say("SOUND", Type.monoStrong, l.soundInk, lines = 1)
            Say(d.name, if (full) Type.headline else Type.subheadline.weight(600), lines = 2)
            if (!d.sound.isNullOrEmpty()) Say(d.sound, Type.caption, l.soft, lines = if (full) 2 else 1)
            if (height >= 120.dp && maker != null) Say("Made by $maker", Type.caption, l.muted, lines = 2)
        }
    }
}

/** the rack's rail at a unit's left edge: the holes a hardware rack has (quiet); held, the unit is carried by it */
@Composable
private fun Rail(carry: Modifier) {
    val l = look
    Box(Modifier.width(12.dp).fillMaxHeight().then(carry).drawBehind {
        drawRect(l.raise2)
        val r = 2.5.dp.toPx(); val y = 12.5.dp.toPx()
        drawCircle(l.ground, r, Offset(size.width / 2, y)); drawCircle(l.ground, r, Offset(size.width / 2, size.height - y))
    })
}

/** a chain's zone across the 88 keys, and the keys it holds now as dots */
@Composable
private fun ZoneStrip(lo: Int, hi: Int, keys: () -> List<Int>, hue: Color, modifier: Modifier) {
    val l = look
    Spacer(modifier.drawBehind {
        fun x(m: Int) = size.width * (m.coerceIn(21, 108) - 21) / 87f
        val r = CornerRadius(4.dp.toPx())
        drawRoundRect(l.raise2, cornerRadius = r)
        drawRoundRect(hue.copy(alpha = 0.28f), Offset(x(lo).coerceAtMost(size.width - 4.dp.toPx()), 0f), Size(maxOf(4.dp.toPx(), x(hi) - x(lo)), size.height), r)
        for (k in keys()) { drawCircle(hue.copy(alpha = 0.35f), 5.dp.toPx(), Offset(x(k), size.height / 2)); drawCircle(hue, 3.dp.toPx(), Offset(x(k), size.height / 2)) }
    })
}

// ---- an empty rack ----

/** a rack with nothing in it yet is the welcome: a Sound to play is one press away, and the keyboard below plays it */
@Composable
private fun RackEmpty(store: RackStore, chain: RackChain?, adding: (AddTarget) -> Unit) {
    val l = look
    val sounds = remember(store.modules) {
        val all = store.modules.filter { it.kind == "instrument" }
        val first = listOf("braids", "plaits", "krautdrums", "tablor", "moog", "hush1")
        (first.mapNotNull { id -> all.firstOrNull { it.module == id } } + all.filter { it.module !in first }).take(2)
    }
    val n = store.modules.size
    Box(Modifier.fillMaxSize().verticalScroll(rememberScrollState()), Alignment.TopCenter) {
        BoxWithConstraints(Modifier.widthIn(max = 956.dp).fillMaxWidth()) {
            val phone = maxWidth < 600.dp
            Column(Modifier.padding(if (phone) 18.dp else 28.dp), Arrangement.spacedBy(14.dp)) {
                Say("YOUR RACK · READY", Type.monoStrong.copy(letterSpacing = 1.2f.spx()), l.soundInk)
                Say("Pick a Sound. Play.", Type.largeTitle, modifier = Modifier.semantics { heading() })
                Say("$n instruments are on this device. The keyboard below plays the first you choose.", Type.title3.weight(400), l.soft, Modifier.padding(bottom = 8.dp))
                val cards: List<@Composable (Modifier) -> Unit> = sounds.map<RackModule, @Composable (Modifier) -> Unit> { m -> { mod ->
                    Column(mod.card(l).press { if (chain != null) store.add(m, chain.id, true) else store.newChain(m) }
                        .clearAndSetSemantics { contentDescription = "Choose ${m.name}" + (m.maker?.let { ", made by $it" } ?: ""); role = Role.Button; onClick { if (chain != null) store.add(m, chain.id, true) else store.newChain(m); true } }.padding(12.dp), Arrangement.spacedBy(8.dp)) {
                        RackPicture(m.module, Modifier.fillMaxWidth())
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) { KindDot("instrument"); Say("SOUND", Type.monoStrong, l.soundInk) }
                        Say(m.name, Type.title3.weight(700))
                        if (!m.maker.isNullOrEmpty()) Say("Made by ${m.maker}", Type.caption, l.muted)
                    } } } + { mod ->
                    Column(mod.heightIn(min = 180.dp).card(l, l.soundBack, line = l.sound.copy(alpha = 0.45f)).press { adding(AddTarget(chain?.id, RackKind.Sound)) }.padding(16.dp), Arrangement.spacedBy(10.dp)) {
                        Say("All $n instruments", Type.title3.weight(700))
                        Say("Sounds, Audio FX and MIDI FX, each with its maker. Search by name or by what it is.", Type.subheadline, l.soft)
                        Spacer(Modifier.height(12.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) { Say("BROWSE", Type.monoStrong, l.soundInk); Sym(Icons.AutoMirrored.Outlined.ArrowForward, 14.dp, l.soundInk) }
                    } }
                if (phone) for (c in cards) c(Modifier.fillMaxWidth())
                else Row(Modifier.fillMaxWidth().height(IntrinsicSize.Max), Arrangement.spacedBy(12.dp)) { for (c in cards) c(Modifier.weight(1f).fillMaxHeight()) }
                if (!store.inAccount()) Row(Modifier.padding(top = 10.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                    Sym(Icons.Outlined.Hub, 18.dp, l.muted); Say("Your other Pungs: sign in with pung.live in Setup, whenever you like.", Type.subheadline, l.muted)
                }
            }
        }
    }
}

internal fun Float.spx() = androidx.compose.ui.unit.TextUnit(this, androidx.compose.ui.unit.TextUnitType.Sp)
