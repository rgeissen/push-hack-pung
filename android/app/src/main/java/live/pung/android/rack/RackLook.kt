// The Pung Rack's look on Android: Pung's own colours (src/web/app.css; the iPad's RackLook.swift, number for number),
// light and dark; an instrument's screen stays dark in both. Sound orange, Audio FX green, MIDI FX violet; live signals
// cyan. And its type: the iPad's sizes and weights in the system's own typeface, as there.
package live.pung.android.rack

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.material3.LocalContentColor
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp

@Immutable
class Look(val dark: Boolean) {
    private fun pair(d: Long, l: Long) = Color(0xFF000000 or (if (dark) d else l))
    val ground = pair(0x0b0c0d, 0xf6f5f2)
    val panel = pair(0x121416, 0xffffff)
    val raise = pair(0x181b1e, 0xefeee9)
    val raise2 = pair(0x1f2327, 0xe6e4de)
    val line = pair(0x2a2f34, 0xdcd9d2)
    val line2 = pair(0x3a4047, 0xc8c4bb)
    val fg = pair(0xeceef0, 0x17181a)
    val muted = pair(0x8b929b, 0x595d63)
    val soft = pair(0xc3c8ce, 0x3d4146)
    val sound = pair(0xff8a1f, 0x9a4703)
    val soundInk = pair(0xffb36b, 0x8f4203)
    val soundBack = pair(0x1f1710, 0xfff1e3)
    val midi = pair(0xa391ff, 0x5a43cc)
    val audio = pair(0x33d1a4, 0x0a6e52)
    val live = pair(0x3cc8e6, 0x0a6579)
    val warn = pair(0xff5a4e, 0xa8271d)
    val screen = Color(0xFF0b0c0d)
    /** words on an orange fill, on a cyan one */
    val onSound = pair(0x1a0e02, 0xffffff)
    val onLive = pair(0x04161b, 0xffffff)
    /** the level meters' top, where a chain comes near its limit */
    val hot = pair(0xf2c94c, 0x7a5700)
    // the logo's inks (site/brand)
    val logoP = pair(0xff8a1f, 0xd6600a)
    val logoDot = pair(0x4fcbe6, 0x08809f)
    val logoWord = pair(0xeeece7, 0x15171a)

    /** a chain's own hue, for its band on the keyboard and its note dots: eight, then again */
    private val hues = listOf(pair(0xff8a1f, 0x9a4703), pair(0x3cc8e6, 0x0a6579), pair(0xa391ff, 0x5a43cc), pair(0x33d1a4, 0x0a6e52),
        pair(0xf2c94c, 0x7a5700), pair(0x6ea8ff, 0x2a56b4), pair(0xff7a7a, 0xa8271d), pair(0x9be15d, 0x3f6e12))
    fun hue(i: Int) = hues[Math.floorMod(i, hues.size)]
    fun kind(k: String) = when (k) { "midi_fx" -> midi; "audio_fx" -> audio; else -> sound }
}

fun kindTitle(k: String) = RackKind.of(k)?.title ?: k

val LocalLook = staticCompositionLocalOf { Look(true) }
val look: Look @Composable @ReadOnlyComposable get() = LocalLook.current

val Mono = FontFamily.Monospace

/** the type, by the iPad's names and sizes */
object Type {
    private fun of(size: Int, line: Int, w: Int = 400, f: FontFamily = FontFamily.Default) = TextStyle(fontFamily = f, fontWeight = FontWeight(w), fontSize = size.sp, lineHeight = line.sp)
    val largeTitle = of(34, 41, 800)
    val title = of(28, 34, 700)
    val title2 = of(22, 28, 800)
    val title3 = of(20, 25, 700)
    val headline = of(17, 22, 600)
    val body = of(17, 22)
    val callout = of(16, 21)
    val subheadline = of(15, 20)
    val footnote = of(13, 18)
    val caption = of(12, 16)
    val caption2 = of(11, 13)
    val mono = of(12, 16, 400, Mono)
    val monoStrong = of(12, 16, 600, Mono)
    val monoSub = of(15, 20, 400, Mono)
}

fun TextStyle.weight(w: Int) = copy(fontWeight = FontWeight(w))

/** everything of the app stands in this */
@Composable
fun PungTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    val l = Look(dark)
    val scheme = (if (dark) darkColorScheme() else lightColorScheme()).copy(
        primary = l.sound, onPrimary = l.onSound, secondary = l.live, onSecondary = l.onLive, background = l.ground, onBackground = l.fg,
        surface = l.panel, onSurface = l.fg, onSurfaceVariant = l.muted, surfaceVariant = l.raise, surfaceContainer = l.panel,
        surfaceContainerLow = l.panel, surfaceContainerHigh = l.raise, surfaceContainerHighest = l.raise2, surfaceTint = l.panel,
        outline = l.line2, outlineVariant = l.line, error = l.warn, secondaryContainer = l.raise2, onSecondaryContainer = l.fg,
        primaryContainer = l.soundBack, onPrimaryContainer = l.soundInk)
    MaterialTheme(colorScheme = scheme) {
        CompositionLocalProvider(LocalLook provides l, LocalContentColor provides l.fg, androidx.compose.material3.LocalTextStyle provides Type.body, content = content)
    }
}
