// Pung's own picture on Android: the logo and its mark drawn from their geometry, never a picture (site/brand/make.py),
// and the dot's ride exactly as pung.live's front page plays it (site/ride.js), line by line as the iPad has it
// (ios/shared/Rack/PungBrand.swift). The mark's dot is alive in the rail: it turns down the P's bowl with the master
// level, rides while Pung works, and dims when the player's other Pungs are out of reach. Never a sound.
package live.pung.android.rack

import android.provider.Settings
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import java.util.Locale
import kotlin.math.PI
import kotlin.math.ceil
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow
import kotlin.math.sqrt

/** motion turned down on this device (Settings, Accessibility, Remove animations) */
@Composable
fun reduceMotion(): Boolean {
    val c = LocalContext.current
    return remember { Settings.Global.getFloat(c.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f }
}

/** an SVG path of the brand's files (absolute M L H V C Q Z only: all the logo uses), and "where after this length" */
class BrandPath(d: String) {
    val path = Path()
    private val pts = ArrayList<Offset>()
    private val len: FloatArray
    val length: Float get() = len.last()

    init {
        val toks = Regex("[A-Za-z]|-?[0-9.]+(?:e-?[0-9]+)?").findAll(d).map { it.value }.toList()
        var i = 0
        var cmd = "M"
        var at = Offset.Zero
        var start = Offset.Zero
        fun n() = toks[i++].toFloat()
        fun p() = Offset(n(), n())
        fun flat(steps: Int, f: (Float) -> Offset) { for (s in 1..steps) pts += f(s / steps.toFloat()) }
        while (i < toks.size) {
            if (toks[i][0].isLetter()) { cmd = toks[i++]; if (cmd == "Z") { path.close(); pts += start; at = start; continue } }
            when (cmd) {
                "M" -> { at = p(); start = at; path.moveTo(at.x, at.y); pts += at; cmd = "L" }
                "L" -> { at = p(); path.lineTo(at.x, at.y); pts += at }
                "H" -> { at = Offset(n(), at.y); path.lineTo(at.x, at.y); pts += at }
                "V" -> { at = Offset(at.x, n()); path.lineTo(at.x, at.y); pts += at }
                "C" -> {
                    val a = at; val b = p(); val c = p(); val e = p()
                    path.cubicTo(b.x, b.y, c.x, c.y, e.x, e.y)
                    flat(64) { t -> val u = 1 - t; a * (u * u * u) + b * (3 * u * u * t) + c * (3 * u * t * t) + e * (t * t * t) }
                    at = e
                }
                "Q" -> {
                    val a = at; val c = p(); val e = p()
                    path.quadraticTo(c.x, c.y, e.x, e.y)
                    flat(48) { t -> val u = 1 - t; a * (u * u) + c * (2 * u * t) + e * (t * t) }
                    at = e
                }
                else -> i++
            }
        }
        var acc = 0f
        len = FloatArray(pts.size) { k -> if (k > 0) acc += hypot(pts[k].x - pts[k - 1].x, pts[k].y - pts[k - 1].y); acc }
    }

    /** the point this far along (SVG's getPointAtLength) */
    fun point(at: Float): Offset {
        val s = at.coerceIn(0f, length)
        var lo = 0; var hi = len.size - 1
        while (hi - lo > 1) { val m = (lo + hi) / 2; if (len[m] <= s) lo = m else hi = m }
        val q = (s - len[lo]) / max(1e-6f, len[hi] - len[lo])
        return pts[lo] + (pts[hi] - pts[lo]) * q
    }
}

/** the logo's geometry, in the big logo's units (viewBox 0 -250 2770 958; the mark's own units scaled by S and moved) */
object Geo {
    const val S = 11.9304f; const val MX = -187.9f; const val MY = -44.7f; const val UX = 524.1f
    fun m(p: Offset) = Offset(p.x * S + MX, p.y * S + MY)
    val p = BrandPath("M20 57 V8 H36 C55.5 8 55.5 34 36 34 H20")
    const val pStroke = 8.5f
    /** the bowl the dot turns on, the twist's way */
    val bowl = BrandPath("M24 8 H36 C55.5 8 55.5 34 36 34 H24")
    val ung by lazy { BrandPath(UNG) }
    val rest = Offset(372.8f, 99.7f)
    const val dotR = 65.6f; const val gapR = 97.8f
    /** the drawing's box (the room above the letters is the ride's), and the letters alone */
    val box = Rect(Offset(0f, -250f), Size(2770f, 958f))
    val still = Rect(Offset(0f, -12f), Size(2770f, 722f))
    const val restAt = 0.345f
    /** on the bowl: at rest its shoulder, turned down by the level */
    fun turned(u: Float) = restAt + (0.9f - restAt) * u.coerceIn(0f, 1f)
}

/** the ride, as site/ride.js plays it: out of the G, along each letter, a hop to the next, onto the P's bowl, down it and back */
class PungRide private constructor() {
    class Frame(val at: Offset, val r: Float, val gap: Float)
    private val pts: Array<Offset>
    private val times: DoubleArray
    val run: Double
    val duration: Double get() = IN + run + TWIST

    init {
        fun g(x: Number) = String.format(Locale.ROOT, "%.1f", Geo.UX + x.toFloat())
        val r = Geo.rest
        val way = BrandPath(listOf("M ${g(1960)} 367", "H ${g(2190)}", "V 500", "C ${g(2190)} 600 ${g(2080)} 653 ${g(1911)} 653",
            "C ${g(1740)} 653 ${g(1633)} 540 ${g(1633)} 343", "C ${g(1633)} 40 ${g(1560)} -170 ${g(1480)} -170",
            "C ${g(1400)} -170 ${g(1360)} -80 ${g(1360)} 40", "V 600", "Q ${g(1360)} 650 ${g(1325)} 608", "L ${g(915)} 78",
            "C ${g(840)} -20 ${g(770)} -170 ${g(690)} -170", "C ${g(630)} -170 ${g(596.5)} -80 ${g(596.5)} 40", "V 430",
            "C ${g(596.5)} 590 ${g(500)} 653 ${g(363)} 653", "C ${g(226)} 653 ${g(133.5)} 590 ${g(133.5)} 430", "V 60",
            "C ${g(133.5)} -150 ${r.x + 150} -220 ${r.x + 60} -120", "Q ${r.x + 10} -40 ${r.x} ${r.y}").joinToString(" "))
        val l = way.length.toDouble(); val n = ceil(l / 6).toInt()
        val top = -170.0; val v0 = 620.0; val fall = 6200.0
        pts = Array(n + 1) { way.point((l * it / n).toFloat()) }
        times = DoubleArray(n + 1)
        for (i in 1..n) {
            val y = (pts[i - 1].y + pts[i].y) / 2.0; val s = l * (i - 1) / n
            times[i] = times[i - 1] + l / n / (sqrt(v0 * v0 + 2 * fall * max(0.0, y - top)) * min(1.0, 0.25 + s / 360))   // (it sets off gently)
        }
        run = times[n]
    }

    /** where the dot is this long after the ride began (after its end: at rest) */
    fun frame(t: Double): Frame {
        if (t <= IN) { val k = (1 - (1 - max(0.0, t / IN)).pow(3)).toFloat(); return Frame(pts[0], Geo.dotR * k, Geo.gapR * k) }
        if (t < IN + run) {
            val tt = t - IN
            var lo = 0; var hi = times.size - 1
            while (hi - lo > 1) { val m = (lo + hi) / 2; if (times[m] <= tt) lo = m else hi = m }
            return Frame(pts[lo] + (pts[hi] - pts[lo]) * ((tt - times[lo]) / max(1e-9, times[hi] - times[lo])).toFloat(), Geo.dotR, Geo.gapR)
        }
        if (t < duration) return Frame(Geo.m(Geo.bowl.point(Geo.bowl.length * twist(t - IN - run).toFloat())), Geo.dotR, Geo.gapR)
        return Frame(Geo.rest, Geo.dotR, Geo.gapR)
    }

    companion object {
        const val IN = 0.35; const val TWIST = 1.55
        val shared by lazy { PungRide() }
        private fun inOut(u: Double) = if (u < 0.5) 4 * u * u * u else 1 - (-2 * u + 2).pow(3) / 2
        private fun out(u: Double) = 1 - (1 - u).pow(3)
        /** after landing: down the bowl with what it landed with, and back up to where it rests */
        private val turn: List<Triple<Double, Double, (Double) -> Double>> = listOf(Triple(0.0, 0.345, ::inOut), Triple(0.6, 0.9, ::out),
            Triple(0.74, 0.9, ::inOut), Triple(1.5, 0.345, ::inOut), Triple(TWIST, 0.345, ::inOut))
        private fun twist(s: Double): Double {
            for (i in 1 until turn.size) if (s <= turn[i].first) {
                val (t0, f0) = turn[i - 1]; val (t1, f1, how) = turn[i]
                return f0 + (f1 - f0) * how((s - t0) / max(1e-9, t1 - t0))
            }
            return 0.345
        }
    }
}

private val REST = PungRide.Frame(Geo.rest, Geo.dotR, Geo.gapR)

/** the logo (the P, U N G, the dot in its gap) into the place it has; drawn in a layer of its own, for the gap */
private fun DrawScope.logo(l: Look, dot: PungRide.Frame, box: Rect, alpha: Float = 1f) {
    val k = min(size.width / box.width, size.height / box.height)
    withTransform({
        translate((size.width - box.width * k) / 2 - box.left * k, (size.height - box.height * k) / 2 - box.top * k)
        scale(k, k, Offset.Zero)
    }) {
        withTransform({ translate(Geo.MX, Geo.MY); scale(Geo.S, Geo.S, Offset.Zero) }) {
            drawPath(Geo.p.path, l.logoP, style = Stroke(Geo.pStroke, cap = StrokeCap.Round, join = StrokeJoin.Round))
        }
        withTransform({ translate(Geo.UX, 0f) }) { drawPath(Geo.ung.path, l.logoWord) }
        if (dot.gap > 0.5f) drawCircle(Color.Black, dot.gap, dot.at, blendMode = BlendMode.DstOut)
        if (dot.r > 0.5f) drawCircle(l.logoDot, dot.r, dot.at, alpha = alpha)
    }
}

private val Layered = Modifier.graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }

/** the time in seconds while it is wanted, a frame at a time */
@Composable
internal fun frames(on: Boolean): () -> Double {
    var t by remember { mutableLongStateOf(0L) }
    LaunchedEffect(on) { while (on) withFrameNanos { t = it } }
    return { t / 1e9 }
}

/** where a dot that rides while Pung works is now: how far down the bowl, and how bright */
private fun riding(s: Double, still: Boolean): Pair<Float, Float> {
    val u = (0.5 - 0.5 * cos(s * 2 * PI / 1.6)).toFloat()
    return if (still) 0f to 0.55f + 0.45f * (1 - u) else u to 1f
}

/** the big logo, riding ([seconds] since the ride began; null: at rest) */
@Composable
fun PungRideLogo(modifier: Modifier, box: Rect = Geo.box, seconds: (() -> Double)? = null) {
    val l = look
    Canvas(modifier.aspectRatio(box.width / box.height).then(Layered).semantics { contentDescription = "Pung"; role = Role.Image }) {
        logo(l, seconds?.let { PungRide.shared.frame(it()) } ?: REST, box)
    }
}

/** the logo for the rail (the letters alone), its dot alive as the mark's is */
@Composable
fun PungRailLogo(modifier: Modifier, turn: () -> Double = { 0.0 }, working: Boolean = false, dim: Boolean = false) {
    val l = look; val still = reduceMotion(); val now = frames(working)
    Canvas(modifier.aspectRatio(Geo.still.width / Geo.still.height).then(Layered)) {
        var (u, alpha) = if (working) riding(now(), still) else turn().toFloat() to (if (dim) 0.35f else 1f)
        val b = Geo.bowl
        val at = Geo.m(b.point(b.length * Geo.turned(u))) + (Geo.rest - Geo.m(b.point(b.length * Geo.restAt)))
        logo(l, PungRide.Frame(at, Geo.dotR, Geo.gapR), Geo.still, alpha)
    }
}

/** the mark (the P and its dot) at any size: below 24 the small mark's heavier stroke and bigger dot (site/brand) */
@Composable
fun PungMark(size: Dp = 28.dp, modifier: Modifier = Modifier, turn: () -> Double = { 0.0 }, working: Boolean = false, dim: Boolean = false) {
    val l = look; val still = reduceMotion(); val now = frames(working)
    Spacer(modifier.size(size).then(Layered).drawBehind {
        val small = size < 24.dp
        val k = min(this.size.width, this.size.height) / 64f
        withTransform({ translate(-3.3f * k, 0f); scale(k, k, Offset.Zero) }) {
            val (u, alpha) = if (working) riding(now(), still) else turn().toFloat() to (if (dim) 0.35f else 1f)
            val b = Geo.bowl
            val at = b.point(b.length * Geo.turned(u)) + (Offset(47f, 12.1f) - b.point(b.length * Geo.restAt))
            drawPath(Geo.p.path, l.logoP, style = Stroke(if (small) 10f else 8.5f, cap = StrokeCap.Round, join = StrokeJoin.Round))
            drawCircle(Color.Black, if (small) 10.5f else 8.2f, at, blendMode = BlendMode.DstOut)
            drawCircle(l.logoDot, if (small) 8f else 5.5f, at, alpha = alpha)
        }
    })
}

/** a wait in Pung's own motion: the small mark with its dot riding */
@Composable
fun PungWait(size: Dp = 18.dp) = PungMark(size, working = true)

/** U, N and G, filled (the logo's units, moved right by UX) */
private const val UNG = "M362.978271484375 698.0Q274.95654296875 698.0 211.6051025390625 669.659423828125Q148.253662109375 641.31884765625 114.4130859375 581.159423828125Q80.572509765625 521.0 80.572509765625 428.04345703125V0.0H185.8441162109375V433.934814453125Q185.8441162109375 520.5181884765625 232.289794921875 564.3153076171875Q278.7354736328125 608.1124267578125 362.978271484375 608.1124267578125Q448.210205078125 608.1124267578125 496.15045166015625 564.3153076171875Q544.0906982421875 520.5181884765625 544.0906982421875 433.934814453125V0.0H648.702880859375V428.04345703125Q648.702880859375 521.0 614.3623046875 581.159423828125Q580.021728515625 641.31884765625 516.1757202148438 669.659423828125Q452.3297119140625 698.0 362.978271484375 698.0Z M842.253662109375 686.0V0.0H943.5035400390625L1264.8587646484375 438.630615234375Q1270.1884765625 444.9603271484375 1277.847900390625 456.28460693359375Q1285.50732421875 467.60888671875 1292.826171875 478.927734375Q1300.14501953125 490.24658203125 1304.123291015625 497.8951416015625H1308.7935791015625Q1308.7935791015625 482.5762939453125 1308.7935791015625 467.927734375Q1308.7935791015625 453.2791748046875 1308.7935791015625 438.630615234375V0.0H1410.384033203125V686.0H1313.760986328125L988.76806640625 240.7425537109375Q981.0977783203125 229.731689453125 968.4546508789062 210.41827392578125Q955.8115234375 191.1048583984375 948.514404296875 180.1483154296875H943.8441162109375Q943.8441162109375 195.1265869140625 943.8441162109375 210.11029052734375Q943.8441162109375 225.093994140625 943.8441162109375 240.7425537109375V686.0Z M1916.9456787109375 698.0Q1753.0 698 1665.9891357421875 611.5108642578125Q1578.978271484375 525.021728515625 1578.978271484375 343.0Q1578.978271484375 223.978271484375 1619.4891357421875 145.31341552734375Q1660.0 66.6485595703125 1738.0054321289062 27.32427978515625Q1816.0108642578125 -12.0 1927.9891357421875 -12.0Q1996.297119140625 -12.0 2053.6376953125 3.16485595703125Q2110.978271484375 18.3297119140625 2153.5 48.8297119140625Q2196.021728515625 79.3297119140625 2219.2083129882812 125.3297119140625Q2242.3948974609375 171.3297119140625 2242.3948974609375 234.0H2135.1015625Q2135.1015625 193.0869140625 2119.28271484375 163.46551513671875Q2103.4638671875 133.8441162109375 2075.326171875 114.53070068359375Q2047.1884765625 95.21728515625 2009.9022216796875 86.3875732421875Q1972.615966796875 77.557861328125 1930.0108642578125 77.557861328125Q1871.7137451171875 77.557861328125 1826.4220581054688 92.55242919921875Q1781.13037109375 107.5469970703125 1750.1683959960938 139.0252685546875Q1719.2064208984375 170.5035400390625 1703.3984375 218.62493896484375Q1687.5904541015625 266.746337890625 1687.5904541015625 333.0V354.0Q1687.5904541015625 443.9022216796875 1714.3821411132812 500.1884765625Q1741.173828125 556.4747314453125 1793.1140747070312 582.4584350585938Q1845.0543212890625 608.442138671875 1919.3297119140625 608.442138671875Q1991.1884765625 608.442138671875 2039.4801635742188 587.804443359375Q2087.7718505859375 567.166748046875 2112.6124267578125 525.7427978515625Q2137.4530029296875 484.31884765625 2137.4530029296875 422.44921875V411.49267578125H1901.9674072265625V323.275390625H2242.724609375V686.0H2165.2210693359375L2154.8804931640625 602.4166259765625Q2127.1884765625 635.7137451171875 2090.8804931640625 656.8623046875Q2054.572509765625 678.0108642578125 2011.0996704101562 688.0054321289062Q1967.6268310546875 698.0 1916.9456787109375 698.0Z"
