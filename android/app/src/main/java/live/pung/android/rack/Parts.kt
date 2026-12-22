// The Rack's small parts, each as the iPad has it: switches, the level slider with its detent, meters, the segmented
// choice, sheets and menus in Pung's colours. Every one a finger can press is 44 points at least.
package live.pung.android.rack

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.awaitHorizontalTouchSlopOrCancellation
import androidx.compose.foundation.gestures.horizontalDrag
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.semantics.toggleableState
import androidx.compose.ui.state.ToggleableState
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.delay
import kotlin.math.abs
import kotlin.math.sqrt

/** a press with no ripple, as the iPad's plain buttons have it, said as a button */
@Composable
fun Modifier.press(label: String? = null, enabled: Boolean = true, role: Role = Role.Button, on: () -> Unit): Modifier =
    clickable(remember { MutableInteractionSource() }, null, enabled, label, role, on)

fun Modifier.card(l: Look, ground: Color = l.panel, r: Dp = 14.dp, line: Color = l.line, w: Dp = 1.dp): Modifier {
    val s = RoundedCornerShape(r)
    return clip(s).background(ground, s).border(w, line, s)
}

/** the line round a place to add something: dashed */
fun Modifier.dashed(color: Color, r: Dp, w: Dp = 1.5.dp, on: Dp = 5.dp, off: Dp = 4.dp) = drawBehind {
    val i = w.toPx() / 2
    drawRoundRect(color, Offset(i, i), Size(size.width - 2 * i, size.height - 2 * i), CornerRadius(r.toPx()),
        Stroke(w.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(on.toPx(), off.toPx()))))
}

@Composable
fun Say(t: String, style: TextStyle = Type.body, color: Color = LocalContentColor.current, modifier: Modifier = Modifier, lines: Int = Int.MAX_VALUE, decoration: androidx.compose.ui.text.style.TextDecoration? = null) =
    Text(t, modifier, color = color, style = style, maxLines = lines, overflow = TextOverflow.Ellipsis, softWrap = lines > 1, textDecoration = decoration)

@Composable
fun Sym(i: ImageVector, size: Dp = 20.dp, color: Color = LocalContentColor.current, modifier: Modifier = Modifier) =
    Icon(i, null, modifier.size(size), tint = color)

/** an icon a finger presses: 44 by 44 at least, its words said */
@Composable
fun IconPress(i: ImageVector, words: String, modifier: Modifier = Modifier, size: Dp = 22.dp, color: Color = look.fg, enabled: Boolean = true, on: () -> Unit) =
    Box(modifier.defaultMinSize(44.dp, 44.dp).press(enabled = enabled, on = on).semantics { contentDescription = words }.alpha(if (enabled) 1f else 0.35f), Alignment.Center) { Sym(i, size, color) }

enum class Look3 { Plain, Soft, Strong }

/** a button in words, with a symbol before them where it has one: quiet (its ground raised) or strong (orange) */
@Composable
fun PressButton(words: String?, icon: ImageVector? = null, modifier: Modifier = Modifier, kind: Look3 = Look3.Soft, tint: Color = look.fg, said: String? = null,
                enabled: Boolean = true, style: TextStyle = Type.subheadline.weight(600), height: Dp = 44.dp, fill: Color = look.sound, on: () -> Unit) {
    val l = look
    val ink = if (kind == Look3.Strong) l.onSound else tint
    Row(modifier.heightIn(min = 44.dp).press(enabled = enabled, on = on).then(if (said != null) Modifier.clearAndSetSemantics { contentDescription = said; role = Role.Button } else Modifier)
        .alpha(if (enabled) 1f else 0.4f).padding(vertical = (44.dp - height).coerceAtLeast(0.dp) / 2)
        .heightIn(min = height).background(when (kind) { Look3.Strong -> fill; Look3.Soft -> l.raise2; else -> Color.Transparent }, RoundedCornerShape(50))
        .padding(horizontal = if (words == null) 11.dp else 15.dp), Arrangement.spacedBy(7.dp, Alignment.CenterHorizontally), Alignment.CenterVertically) {
        if (icon != null) Sym(icon, 18.dp, ink)
        if (words != null) Say(words, style, ink, lines = 1)
    }
}

/** one of a few, side by side (the iPad's segmented control) */
@Composable
fun <T> Segmented(all: List<T>, now: T, title: (T) -> String, modifier: Modifier = Modifier, choose: (T) -> Unit) {
    val l = look
    Row(modifier.height(44.dp).padding(vertical = 4.dp).background(l.raise2, RoundedCornerShape(50)).padding(3.dp).selectableGroup()) {
        for (o in all) {
            val on = o == now
            Box(Modifier.weight(1f).fillMaxHeight().clip(RoundedCornerShape(50)).background(if (on) (if (l.dark) l.line2 else Color.White) else Color.Transparent)
                .selectable(on, remember { MutableInteractionSource() }, null, role = Role.Tab) { choose(o) }.padding(horizontal = 6.dp), Alignment.Center) {
                Say(title(o), Type.footnote.weight(if (on) 600 else 500), l.fg, lines = 1)
            }
        }
    }
}

/** a switch on a strip (mute, solo, the limiter): its state in its colour and said to TalkBack */
@Composable
fun RackSwitch(title: String, words: String, on: Boolean, modifier: Modifier = Modifier, fill: Color = look.sound, ink: Color = look.onSound, low: Boolean = false /* drawn lower than its touch, for a one-line row */, set: (Boolean) -> Unit) {
    val l = look; val h = LocalHapticFeedback.current; val s = RoundedCornerShape(9.dp)
    Box(modifier.defaultMinSize(44.dp, 44.dp).press { h.performHapticFeedback(HapticFeedbackType.TextHandleMove); set(!on) }
        .clearAndSetSemantics { contentDescription = words; role = Role.Switch; toggleableState = ToggleableState(on) }
        .padding(vertical = if (low) 4.dp else 0.dp).defaultMinSize(44.dp, if (low) 36.dp else 44.dp).background(if (on) fill else l.raise, s).border(1.dp, if (on) fill else l.line2, s).padding(horizontal = if (title.length > 1) 12.dp else 0.dp), Alignment.Center) {
        Say(title, Type.subheadline.weight(600), if (on) ink else l.soft, lines = 1)
    }
}

/** how high a level stands in its meter */
fun meterOf(level: Double) = sqrt(level.coerceIn(0.0, 1.0)).toFloat()

/** a level meter: two thin bars in their track; the level is read as it is drawn, so nothing around it is made again */
@Composable
fun RackMeter(height: Dp = 30.dp, modifier: Modifier = Modifier, level: () -> Double) {
    val l = look
    Canvas(modifier.size(8.dp, height).clearAndSetSemantics { }) {
        val w = 3.dp.toPx(); val r = CornerRadius(1.5.dp.toPx()); val v = meterOf(level())
        for (i in 0..1) {
            val x = i * 5.dp.toPx()
            drawRoundRect(l.line.copy(alpha = 0.45f), Offset(x, 0f), Size(w, size.height), r)
            if (v > 0) drawRoundRect(l.live, Offset(x, size.height * (1 - v)), Size(w, size.height * v), r)
        }
    }
}

/** a level meter lying down: the master in the bar, a one-line unit's */
@Composable
fun RackHMeter(modifier: Modifier, level: () -> Double) {
    val l = look
    Canvas(modifier.height(5.dp).clearAndSetSemantics { }) {
        val v = meterOf(level()); val r = CornerRadius(size.height / 2)
        drawRoundRect(l.line.copy(alpha = 0.6f), cornerRadius = r)
        if (v > 0) drawRoundRect(if (v > 0.94f) l.hot else l.live, size = Size(size.width * v, size.height), cornerRadius = r)
    }
}

@Composable
fun KindDot(kind: String) = Box(Modifier.size(7.dp).background(look.kind(kind), CircleShape))

/**
 * a slider with a detent: a tick and a little pull where it passes its centre value (0 dB, the middle), and a double tap
 * puts it back there. A drag moves it from where it stands: a finger that lands on it to scroll changes nothing.
 */
@Composable
fun DetentSlider(value: Double, min: Double, max: Double, detent: Double, words: String, text: (Double) -> String, modifier: Modifier = Modifier,
                 moving: (Double) -> Unit = {}, commit: (Double) -> Unit) {
    val l = look; val haptic = LocalHapticFeedback.current
    var held by remember { mutableStateOf<Double?>(null) }
    val shown = held ?: value
    val now by rememberUpdatedState(value); val onMoving by rememberUpdatedState(moving); val onCommit by rememberUpdatedState(commit)
    Canvas(modifier.height(44.dp).semantics {
        contentDescription = words; stateDescription = text(shown)
        progressBarRangeInfo = ProgressBarRangeInfo(shown.toFloat(), min.toFloat()..max.toFloat())
        setProgress { v -> onCommit(v.toDouble().coerceIn(min, max)); true }
    }.pointerInput(min, max, detent) {
        var lastTap = 0L
        awaitEachGesture {
            val down = awaitFirstDown()
            var over = 0f
            val start = awaitHorizontalTouchSlopOrCancellation(down.id) { c, o -> c.consume(); over = o }
            if (start == null) {   // (a tap: the second one within a moment sets it back)
                if (currentEvent.changes.any { it.id == down.id && !it.isConsumed }) {
                    if (down.uptimeMillis - lastTap < 350) { lastTap = 0; haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove); onMoving(detent); onCommit(detent) }
                    else lastTap = down.uptimeMillis
                }
                return@awaitEachGesture
            }
            val span = (size.width - 28.dp.toPx()).coerceAtLeast(1f)
            var raw = now
            fun by(px: Float) {
                raw = (raw + px / span * (max - min)).coerceIn(min, max)
                val v = if (abs(raw - detent) < (max - min) * 0.015) detent else raw
                val was = held ?: now
                if (v != was && (v == detent || (was - detent) * (v - detent) < 0)) haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                held = v; onMoving(v)
            }
            by(over)
            horizontalDrag(start.id) { c -> by(c.position.x - c.previousPosition.x); c.consume() }
            held?.let { onCommit(it) }
            held = null
        }
    }) {
        val r = 14.dp.toPx(); val t = 4.dp.toPx(); val y = size.height / 2
        val x = r + (size.width - 2 * r) * ((shown - min) / (max - min)).toFloat()
        drawRoundRect(l.line2, Offset(2f, y - t / 2), Size(size.width - 4f, t), CornerRadius(t / 2))
        drawRoundRect(l.sound, Offset(2f, y - t / 2), Size((x - 2f).coerceAtLeast(0f), t), CornerRadius(t / 2))
        drawCircle(Color.Black.copy(alpha = 0.18f), r - 1.dp.toPx(), Offset(x, y + 1.5.dp.toPx()))
        drawCircle(Color.White, r - 2.dp.toPx(), Offset(x, y))
    }
}

// ---- menus ----

class MenuItem(val words: String, val icon: ImageVector? = null, val warn: Boolean = false, val checked: Boolean? = null, val enabled: Boolean = true, val on: () -> Unit)

/** a menu's rows; null is a line between two groups */
@Composable
fun PungMenu(open: Boolean, close: () -> Unit, items: () -> List<MenuItem?>) {
    val l = look
    DropdownMenu(open, close, shape = RoundedCornerShape(14.dp), containerColor = if (l.dark) l.raise2 else l.panel, border = BorderStroke(1.dp, l.line)) {
        for (m in if (open) items() else emptyList()) {
            if (m == null) { Box(Modifier.fillMaxWidth().padding(vertical = 4.dp).height(1.dp).background(l.line)); continue }
            val ink = if (m.warn) l.warn else if (m.checked == true) l.sound else l.fg
            DropdownMenuItem({ Say(m.words, Type.callout, ink) }, { close(); m.on() }, Modifier.semantics { m.checked?.let { selected = it } }.widthIn(min = 220.dp), enabled = m.enabled,
                leadingIcon = m.icon?.let { { Sym(it, 20.dp, ink) } })
        }
    }
}

// ---- sheets ----

/** a sheet as the iPad has it: a card over the app where there is room, the whole screen on a phone */
@Composable
fun PungSheet(title: String, close: () -> Unit, width: Dp = 560.dp, height: Dp = 640.dp, confirm: Pair<String, () -> Unit>? = null, dismissable: Boolean = true,
              content: @Composable ColumnScope.() -> Unit) {
    val l = look
    Dialog({ if (dismissable) close() }, DialogProperties(dismissOnClickOutside = dismissable, dismissOnBackPress = dismissable, usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        // (a sheet is a window of its own: the clock over it in the look's colour, dark on a light page)
        val own = (androidx.compose.ui.platform.LocalView.current.parent as? androidx.compose.ui.window.DialogWindowProvider)?.window
        LaunchedEffect(own, l.dark) { own?.let { w -> androidx.core.view.WindowCompat.getInsetsController(w, w.decorView).apply { isAppearanceLightStatusBars = !l.dark; isAppearanceLightNavigationBars = !l.dark } } }
        CompositionLocalProvider(LocalContentColor provides l.fg) {
            BoxWithConstraints(Modifier.fillMaxSize().imePadding(), Alignment.Center) {
                val phone = maxWidth < 600.dp
                // (a press beside the card closes it, as a press outside a sheet does)
                if (!phone && dismissable) Box(Modifier.fillMaxSize().press(on = close).clearAndSetSemantics { })
                val shape: Shape = RoundedCornerShape(if (phone) 0.dp else 22.dp)
                Column((if (phone) Modifier.fillMaxSize() else Modifier.width(width).heightIn(max = minOf(height, maxHeight - 48.dp)))
                    .clip(shape).background(l.ground).then(if (phone) Modifier.systemBarsPadding() else Modifier.border(1.dp, l.line, shape))
                    .pointerInput(Unit) { awaitEachGesture { awaitFirstDown(false) } }.semantics { paneTitle = title }) {
                    Row(Modifier.fillMaxWidth().background(l.panel).padding(horizontal = 6.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        if (dismissable) IconPress(Icons.Outlined.Close, "Cancel", on = close) else Spacer(Modifier.width(44.dp))
                        Say(title, Type.headline, l.fg, Modifier.weight(1f).padding(horizontal = 6.dp).semantics { heading() }, lines = 1)
                        if (confirm != null) PressButton(confirm.first, kind = Look3.Strong, height = 36.dp, on = confirm.second)
                    }
                    Box(Modifier.fillMaxWidth().height(1.dp).background(l.line))
                    content()
                }
            }
        }
    }
}

/** a group of a form: its words over it, its rows on a panel, what it means under it */
@Composable
fun FormGroup(title: String? = null, foot: (@Composable () -> Unit)? = null, content: @Composable ColumnScope.() -> Unit) {
    val l = look
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 9.dp)) {
        if (title != null) Say(title, Type.footnote.weight(600), l.muted, Modifier.padding(start = 14.dp, bottom = 6.dp).semantics { heading() })
        Column(Modifier.fillMaxWidth().card(l, r = 12.dp), content = content)
        if (foot != null) Box(Modifier.padding(start = 14.dp, end = 14.dp, top = 7.dp)) { foot() }
    }
}

/** a number stepped by a finger, one at a time or, held, on and on */
@Composable
fun Stepper(words: String, value: Int, range: IntRange, text: String, set: (Int) -> Unit) {
    val l = look
    Row(Modifier.fillMaxWidth().padding(start = 14.dp, end = 8.dp, top = 4.dp, bottom = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        Say("$words: $text", Type.body, l.fg, Modifier.weight(1f))
        for ((sign, d) in listOf("−" to -1, "+" to 1)) {
            val can = value + d in range
            Box(Modifier.padding(start = 4.dp).size(52.dp, 44.dp).repeating(can) { set(value + d) }.semantics { contentDescription = "$words ${if (d < 0) "down" else "up"}, $text"; role = Role.Button }
                .padding(vertical = 4.dp).background(l.raise2, RoundedCornerShape(9.dp)).alpha(if (can) 1f else 0.35f), Alignment.Center) { Say(sign, Type.title3, l.fg) }
        }
    }
}

/** pressed: once; held: again and again, faster with time */
@Composable
private fun Modifier.repeating(enabled: Boolean, on: () -> Unit): Modifier {
    val act by rememberUpdatedState(on); val can by rememberUpdatedState(enabled)
    val held = remember { MutableInteractionSource() }
    val down by held.collectIsPressedAsState()
    LaunchedEffect(down) {
        if (!down) return@LaunchedEffect
        delay(420)
        var wait = 130L
        while (can) { act(); delay(wait); wait = (wait * 9 / 10).coerceAtLeast(35) }
    }
    return clickable(held, null, enabled, role = Role.Button) { act() }
}
