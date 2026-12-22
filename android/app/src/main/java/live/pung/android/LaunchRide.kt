// The ride, once per new Pung (ios/app/LaunchRide.swift): the first start of the app and the first after an update. It
// fills a wait that exists anyway, Pung waking its instruments, and adds none: it ends when the ride is through AND the
// Rack is ready, and a press ends it as soon as the Rack is. An ordinary start opens straight on the Rack. Never a sound.
package live.pung.android

import android.content.Context
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextGeometricTransform
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import live.pung.android.rack.*

sealed interface LaunchMoment {
    data object First : LaunchMoment
    data object Update : LaunchMoment
    data object Ordinary : LaunchMoment

    companion object {
        /** which start this is, decided once, and kept as seen */
        fun decide(c: Context): LaunchMoment {
            val p = c.packageManager.getPackageInfo(c.packageName, 0); val now = "${p.versionName} (${p.longVersionCode})"
            val seen = c.prefs().getString("ride.seen", null)
            c.prefs().edit().putString("ride.seen", now).apply()
            return if (seen == now) Ordinary else if (seen != null) Update else First
        }
    }
}

/** what this Pung brings, said once after an update (in the player's words) */
private val NEWS = listOf(
    "Sextant, a new instrument" to "Six-operator FM with 32 algorithms and 38 sounds of its own.",
    "Who made it" to "Every instrument names its makers. Press the line to see everyone who worked on it.",
    "In the light" to "Instruments turn light with your mode. Appearance has the original faceplates too.",
    "Run in background" to "Switch it on in Setup and Pung plays on when you leave it.")

@Composable
fun LaunchRide(moment: LaunchMoment, store: RackStore, at: Double? = null, done: () -> Unit) {
    val l = look; val still = reduceMotion()
    val ready = (store.ready && store.modules.isNotEmpty()) || Pung.failed != null
    var over by remember { mutableStateOf(false) }
    var leaving by remember { mutableStateOf(false) }
    val alpha = remember { Animatable(1f) }
    val clock = frames(at == null && !still)
    var began by remember { mutableDoubleStateOf(-1.0) }
    val seconds: () -> Double = { val t = clock(); at ?: if (still) 99.0 else if (t == 0.0) 0.0 else { if (began < 0) began = t; t - began } }
    LaunchedEffect(Unit) { delay(if (still) 600 else (PungRide.shared.duration * 1000).toLong()); over = true; delay(20_000); leaving = true }
    LaunchedEffect(over, ready) { if (over && ready) { delay(if (moment == LaunchMoment.Update) 2600 else if (still) 300 else 900); leaving = true } }
    LaunchedEffect(leaving) { if (leaving) { alpha.animateTo(0f, tween(if (still) 150 else 450)); done() } }
    val words = if (ready && over) (if (moment == LaunchMoment.Update) "Updated to Pung ${Pung.version} · opening your Rack" else "Ready · opening your Rack")
        else maxOf(Pung.instruments, store.modules.size).let { if (it > 0) "Waking $it instruments" else "Waking the instruments" }

    BoxWithConstraints(Modifier.fillMaxSize().alpha(alpha.value).background(l.ground).press { if (ready) leaving = true }) {
        val w = minOf(760.dp, maxWidth * if (maxWidth > maxHeight) 0.56f else 0.78f)
        Column(Modifier.fillMaxSize().padding(bottom = 56.dp), Arrangement.Center, Alignment.CenterHorizontally) {
            Column(verticalArrangement = Arrangement.spacedBy(w * 0.035f)) { PungRideLogo(Modifier.width(w), seconds = seconds); Tagline(w) }
            if (moment == LaunchMoment.Update) Column(Modifier.padding(top = 44.dp, start = 24.dp, end = 24.dp).widthIn(max = 560.dp).card(l, r = 16.dp).padding(22.dp), Arrangement.spacedBy(14.dp)) {
                Say("NEW IN THIS PUNG", Type.monoStrong, l.soundInk)
                for ((a, b) in NEWS) Column(verticalArrangement = Arrangement.spacedBy(3.dp)) { Say(a, Type.headline); Say(b, Type.subheadline, l.soft) }
            }
        }
        Row(Modifier.align(Alignment.BottomCenter).fillMaxWidth().windowInsetsPadding(WindowInsets.safeDrawing).padding(horizontal = 32.dp, vertical = 11.dp), verticalAlignment = Alignment.CenterVertically) {
            Row(Modifier.weight(1f).heightIn(min = 44.dp).clearAndSetSemantics { contentDescription = words; liveRegion = LiveRegionMode.Polite }, Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                if (ready && over) PungMark(18.dp) else PungWait()
                Say(words.uppercase(), Type.monoStrong.copy(letterSpacing = 1.2f.spx()), if (ready && over) l.fg else l.soft)
            }
            Say("PUNG ${Pung.version}", Type.mono.weight(500), l.muted, Modifier.clearAndSetSemantics { }, lines = 1)
        }
    }
}

/** the words under the logo, on one line exactly as wide as it (the brand's lockup): the space between the letters is what is left */
@Composable
private fun Tagline(width: Dp) {
    val l = look; val tm = rememberTextMeasurer()
    Canvas(Modifier.size(width, width * 0.0345f * 1.4f).clearAndSetSemantics { contentDescription = "Open Instrument Network" }) {
        val s = TextStyle(fontWeight = FontWeight(600), fontSize = (width * 0.0345f).toSp(), textGeometricTransform = TextGeometricTransform(1.12f))
        val ls = "OPEN · INSTRUMENT · NETWORK".map { it to tm.measure(it.toString(), s) }
        val bear = size.width * 0.0345f * 0.055f
        val gap = (size.width + 2 * bear - ls.sumOf { it.second.size.width }) / (ls.size - 1)
        var x = -bear
        for ((c, t) in ls) { drawText(t, if (c == '·') l.logoDot else l.muted, Offset(x, (size.height - t.size.height) / 2)); x += t.size.width + gap }
    }
}
