// Who made an instrument, said the same way wherever one is shown (the owner, 2026-12-22, from a mockup): the line
// "Created by X · brought over by Y" under its name, and the sheet a press on it opens, everybody by what they did. The
// words of core's src/web/credits.js and of the iPad's Rack/Credits.swift: change one, change all. Who did what comes with
// the Rack's list of instruments (src/credits.go), which knows it without a catalog and without a network. The
// Acknowledgments, everybody at once, are on Pung's page under Setup.
package live.pung.android.rack

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp

/** of: what of it is theirs, where it is not the whole ("the rim shot") */
data class RackCredit(val name: String, val roles: List<String>, val of: String?)

fun RackModule.credited(role: String) = credits.filter { role in it.roles }

/** the line, in pieces: words, and names (true) */
private fun RackModule.said(): List<Pair<String, Boolean>> {
    val made = credited("created"); val port = credited("brought").filter { it !in made }
    fun names(cs: List<String>) = cs.flatMapIndexed { i, n -> (if (i > 0) listOf(", " to false) else emptyList()) + (n to true) }
    return when {
        made.isNotEmpty() -> listOf("Created by " to false) + names(made.map { it.name }) + (if (port.isEmpty()) emptyList() else listOf(" · brought over by " to false) + names(port.map { it.name }))
        port.isNotEmpty() -> listOf("By " to false) + names(port.map { it.name })
        !maker.isNullOrEmpty() -> listOf("By " to false, maker to true)
        else -> emptyList()
    }
}

/** the line as plain words, or null where nobody is named */
val RackModule.madeBy: String? get() = said().takeIf { it.isNotEmpty() }?.joinToString("") { it.first }

private fun RackModule.line(l: Look): AnnotatedString = buildAnnotatedString {
    for ((t, name) in said()) if (name) withStyle(SpanStyle(color = l.soft, fontWeight = FontWeight.SemiBold)) { append(t) } else append(t)
}

/** the line as words alone, where the whole tile is one press already */
@Composable
fun CreditWords(m: RackModule?, lines: Int = Int.MAX_VALUE) {
    if (m?.madeBy == null) return
    Text(m.line(look), color = look.muted, style = Type.caption, maxLines = lines, overflow = TextOverflow.Ellipsis)
}

/** the line; a press on it opens everybody who worked on it */
@Composable
fun CreditLine(m: RackModule?, modifier: Modifier = Modifier) {
    val words = m?.madeBy ?: return
    var open by remember { mutableStateOf(false) }
    Box(modifier.heightIn(min = 40.dp).press { open = true }.clearAndSetSemantics {
        contentDescription = words; role = Role.Button; onClick("Shows everybody who worked on ${m.name}") { open = true; true }
    }, Alignment.CenterStart) { CreditWords(m) }
    if (open) CreditSheet(m) { open = false }
}

@Composable
fun CreditSheet(m: RackModule, close: () -> Unit) {
    val l = look; val ctx = LocalContext.current
    val rule: @Composable () -> Unit = { Box(Modifier.fillMaxWidth().padding(start = 14.dp).height(1.dp).background(l.line)) }
    val leave = { to: Uri -> runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, to).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }; Unit }
    PungSheet(m.name, close, width = 460.dp) {
        Column(Modifier.verticalScroll(rememberScrollState()).padding(vertical = 8.dp)) {
            for ((role, says) in listOf("created" to "Created by", "brought" to "Brought over by", "refined" to "Refined by", "interface" to "Screens by")) {
                val who = m.credited(role)
                if (who.isNotEmpty()) FormGroup(says) {
                    who.forEachIndexed { i, c ->
                        if (i > 0) rule()
                        val at = Uri.parse("https://pung.live/maker.html").buildUpon().appendQueryParameter("m", c.name).build()
                        Row(Modifier.fillMaxWidth().heightIn(min = 52.dp).press("Opens their page on pung.live") { leave(at) }.semantics(mergeDescendants = true) { }.padding(horizontal = 14.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                            Column(Modifier.weight(1f)) {
                                Say(c.name, Type.headline, l.fg)
                                if (role == "created" && !c.of.isNullOrEmpty()) Say(c.of, Type.footnote, l.muted)
                            }
                            Sym(Icons.AutoMirrored.Outlined.KeyboardArrowRight, 20.dp, l.muted)
                        }
                    }
                }
            }
            if (m.credits.isEmpty() && !m.maker.isNullOrEmpty()) FormGroup("Its author") { Say(m.maker, modifier = Modifier.padding(14.dp)) }
            val facts = listOf("Licence" to m.license, "Version" to m.version).filter { !it.second.isNullOrEmpty() }
            // (thanked where it is true: an instrument somebody else created)
            val foot = listOfNotNull(m.creditNote?.takeIf { it.isNotEmpty() }?.let { "It stands $it." },
                if (m.credited("created").any { it.name != "rgeissen" }) "Thank you. Pung plays their work; it did not make it." else null)
            if (facts.isNotEmpty()) FormGroup(foot = if (foot.isEmpty()) null else ({ Column(verticalArrangement = Arrangement.spacedBy(6.dp)) { for (t in foot) Say(t, Type.footnote, l.muted) } })) {
                facts.forEachIndexed { i, (k, v) ->
                    if (i > 0) rule()
                    Row(Modifier.fillMaxWidth().padding(14.dp).semantics(mergeDescendants = true) { }, Arrangement.spacedBy(12.dp)) { Say(k, modifier = Modifier.weight(1f)); Say(v ?: "", Type.body, l.muted) }
                }
                if (m.page) {
                    rule()
                    Row(Modifier.fillMaxWidth().heightIn(min = 52.dp).press("Opens its page on pung.live") { leave(Uri.parse("https://pung.live/instruments/${m.module}/")) }.padding(horizontal = 14.dp), verticalAlignment = Alignment.CenterVertically) {
                        Say("Licence and source code", Type.body, l.fg, Modifier.weight(1f)); Sym(Icons.AutoMirrored.Outlined.KeyboardArrowRight, 20.dp, l.muted)
                    }
                }
            }
        }
    }
}
