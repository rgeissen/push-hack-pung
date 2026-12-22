// The app's sections down its left edge (ios/app/SectionRail.swift): open, each with its icon and its name; folded, icons
// alone. On a phone upright they stand along the bottom, where a thumb reaches them. Pung's mark heads the rail, its dot
// alive: turned by the Rack's level, riding while Pung works, dim while one of the player's other Pungs is out of reach.
package live.pung.android

import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Brush
import androidx.compose.material.icons.outlined.LightMode
import androidx.compose.material.icons.outlined.ViewSidebar
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.*
import androidx.compose.ui.unit.dp
import live.pung.android.rack.*
import kotlin.math.sqrt

@Composable
fun SectionRail(now: Section, open: Boolean, setOpen: (Boolean) -> Unit, store: RackStore, appearance: Appearance, setAppearance: (Appearance) -> Unit, modifier: Modifier = Modifier, go: (Section) -> Unit) {
    val l = look; val ctx = LocalContext.current
    // (at the largest text sizes the names would take the Rack's room: icons alone, as the iPad has it)
    val big = LocalDensity.current.fontScale > 1.4f
    val names = open && !big
    val working = !store.ready && Pung.failed == null || store.doing != null || SyncMonitor.state.doing != null
    val dim = SyncMonitor.outOfReach
    val head: @Composable () -> Unit = {
        Box(Modifier.heightIn(min = 44.dp).clearAndSetSemantics { contentDescription = "Pung"; stateDescription = if (working) "working" else if (dim) "one of your Pungs is out of reach" else "" }, Alignment.Center) {
            val turn = { sqrt(store.masterLevel) }
            if (names) PungRailLogo(Modifier.height(26.dp), turn, working, dim) else PungMark(34.dp, turn = turn, working = working, dim = dim)
        }
    }
    val fold: @Composable () -> Unit = { if (!big) IconPress(Icons.Outlined.ViewSidebar, if (open) "Fold the sections to icons" else "Show the sections' names", color = l.soft) { setOpen(!open) } }
    Column(modifier.fillMaxHeight().background(l.panel).drawBehind { drawRect(l.line, Offset(size.width - 1.dp.toPx(), 0f), Size(1.dp.toPx(), size.height)) }.windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Start + WindowInsetsSides.Vertical))
        .then(if (reduceMotion()) Modifier else Modifier.animateContentSize()).width(if (names) 200.dp else 72.dp).verticalScroll(rememberScrollState()).padding(horizontal = if (names) 12.dp else 10.dp, vertical = 10.dp).selectableGroup(),
        Arrangement.spacedBy(4.dp), if (names) Alignment.Start else Alignment.CenterHorizontally) {
        if (names) Row(Modifier.fillMaxWidth().padding(start = 12.dp, bottom = 10.dp), Arrangement.SpaceBetween, Alignment.CenterVertically) { head(); fold() }
        else { head(); fold() }
        for (s in Section.entries) RailRow(s.title, s.icon, names, s == now, null) { go(s) }
        Box(Modifier.fillMaxWidth().padding(horizontal = 6.dp, vertical = 4.dp).height(1.dp).background(l.line))
        var menu by remember { mutableStateOf(false) }
        Box {
            RailRow("Appearance", appearance.icon, names, false, appearance.title) { menu = true }
            PungMenu(menu, { menu = false }) { appearanceItems(ctx, appearance, setAppearance) }
        }
    }
}

/** the three, and under them how the instruments' faceplates go in the light */
fun appearanceItems(ctx: android.content.Context, now: Appearance, set: (Appearance) -> Unit): List<MenuItem?> =
    Appearance.entries.map { a -> MenuItem(a.title, a.icon, checked = a == now) { set(a) } } + null +
        MenuItem("Original faceplates", Icons.Outlined.Brush, checked = !Faceplates.light) { Faceplates.set(ctx, false) } +
        MenuItem("Light faceplates", Icons.Outlined.LightMode, checked = Faceplates.light) { Faceplates.set(ctx, true) }

@Composable
private fun RailRow(title: String, icon: ImageVector, names: Boolean, on: Boolean, value: String?, go: () -> Unit) {
    val l = look; val ink = if (on) l.sound else l.fg
    Row(Modifier.fillMaxWidth().heightIn(min = 50.dp).clip(RoundedCornerShape(12.dp)).background(if (on) l.raise2 else Color.Transparent).press(on = go)
        .clearAndSetSemantics { contentDescription = title; if (value != null) { stateDescription = value; role = Role.Button } else { selected = on; role = Role.Tab }; onClick { go(); true } }.padding(horizontal = if (names) 12.dp else 0.dp),
        if (names) Arrangement.spacedBy(14.dp) else Arrangement.Center, Alignment.CenterVertically) {
        Sym(icon, 24.dp, ink)
        // (Appearance names its choice under itself: beside it, the two had not the room)
        if (names) Column(Modifier.weight(1f)) { Say(title, Type.body.weight(if (on) 600 else 400), ink, lines = 1); if (value != null) Say(value, Type.caption, l.muted, lines = 1) }
    }
}

/** the sections along the bottom of a phone upright, Appearance at their end */
@Composable
fun SectionBar(now: Section, appearance: Appearance, setAppearance: (Appearance) -> Unit, go: (Section) -> Unit) {
    val l = look; val ctx = LocalContext.current
    var menu by remember { mutableStateOf(false) }
    Row(Modifier.fillMaxWidth().background(l.panel).drawBehind { drawRect(l.line, size = Size(size.width, 1.dp.toPx())) }.windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom)).selectableGroup()) {
        for (s in Section.entries) {
            val on = s == now; val ink = if (on) l.sound else l.soft
            Column(Modifier.weight(1f).heightIn(min = 56.dp).press { go(s) }.clearAndSetSemantics { contentDescription = s.title; selected = on; role = Role.Tab; onClick { go(s); true } }, Arrangement.spacedBy(3.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
                Sym(s.icon, 23.dp, ink); Say(s.title, Type.caption2.weight(if (on) 600 else 500), ink, lines = 1)
            }
        }
        Box(Modifier.weight(0.7f)) {
            Column(Modifier.fillMaxWidth().heightIn(min = 56.dp).press { menu = true }.clearAndSetSemantics { contentDescription = "Appearance"; stateDescription = appearance.title; role = Role.Button; onClick { menu = true; true } }, Arrangement.spacedBy(3.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
                Sym(appearance.icon, 23.dp, l.soft); Say("Look", Type.caption2.weight(500), l.soft, lines = 1)
            }
            PungMenu(menu, { menu = false }) { appearanceItems(ctx, appearance, setAppearance) }
        }
    }
}
