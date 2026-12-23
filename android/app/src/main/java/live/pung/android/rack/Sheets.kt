// The Rack's sheets: an instrument chosen, a chain's channel and keys, the rack saved as the stack it is.
package live.pung.android.rack

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.UnfoldMore
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay

@Composable
private fun Field(value: TextFieldValue, change: (TextFieldValue) -> Unit, hint: String, modifier: Modifier = Modifier, done: () -> Unit = {}, action: ImeAction = ImeAction.Done, focus: FocusRequester? = null) {
    val l = look
    BasicTextField(value, change, modifier.semantics { contentDescription = hint }.then(if (focus != null) Modifier.focusRequester(focus) else Modifier), singleLine = true, textStyle = Type.body.copy(color = l.fg), cursorBrush = SolidColor(l.sound),
        keyboardOptions = KeyboardOptions(if (action == ImeAction.Done) KeyboardCapitalization.Sentences else KeyboardCapitalization.None, imeAction = action), keyboardActions = KeyboardActions { done() },
        decorationBox = { inner -> Box(contentAlignment = Alignment.CenterStart) { if (value.text.isEmpty()) Say(hint, Type.body, l.muted, Modifier.clearAndSetSemantics { }); inner() } })
}

// ---- adding ----

@Composable
fun AddSheet(store: RackStore, target: AddTarget, close: () -> Unit) {
    val l = look; val haptic = LocalHapticFeedback.current
    var kind by remember { mutableStateOf(target.kind) }
    var search by remember { mutableStateOf(TextFieldValue("")) }
    val q = search.text.trim()
    val list = store.modules.filter { it.kind == kind.raw && (q.isEmpty() || it.name.contains(q, true) || (it.madeBy ?: "").contains(q, true) || (it.tags ?: "").contains(q, true)) }
    val title = if (target.chain == null) "New chain" else "Add to ${store.chain(target.chain)?.name ?: "the chain"}"
    fun pick(m: RackModule) {
        haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
        close()
        if (target.chain == null) store.newChain(m) else store.add(m, target.chain)
    }
    PungSheet(title, close) {
        // (a chain may begin with an effect: a new one names the Sound first)
        Segmented(if (target.chain == null) listOf(RackKind.Sound, RackKind.Audio, RackKind.Midi) else RackKind.entries, kind, { it.title }, Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp)) { kind = it }
        Row(Modifier.padding(horizontal = 16.dp).fillMaxWidth().heightIn(min = 44.dp).background(l.raise2, RoundedCornerShape(12.dp)).padding(start = 12.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
            Sym(Icons.Outlined.Search, 20.dp, l.muted)
            Field(search, { search = it }, "Search", Modifier.weight(1f), action = ImeAction.Search)
            if (search.text.isNotEmpty()) IconPress(Icons.Outlined.Close, "Clear the search", size = 18.dp, color = l.muted) { search = TextFieldValue("") }
        }
        if (list.isEmpty()) Column(Modifier.fillMaxWidth().padding(40.dp), Arrangement.spacedBy(6.dp), Alignment.CenterHorizontally) {
            Say(if (q.isEmpty()) "Pung is reading its instruments" else "No results for “$q”", Type.headline)
            if (q.isNotEmpty()) Say("Search by name, by maker or by what it is.", Type.subheadline, l.muted)
        } else LazyColumn(Modifier.fillMaxWidth(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 16.dp)) {
            items(list, { it.id }) { m ->
                // (the row chooses it; the line under it says who made it, and a press there everybody)
                Column(Modifier.fillMaxWidth().padding(top = 10.dp, bottom = 4.dp)) {
                    Column(Modifier.fillMaxWidth().press { pick(m) }.semantics(mergeDescendants = true) { }, Arrangement.spacedBy(6.dp)) {
                        RackPicture(m.module, Modifier.widthIn(max = 360.dp).fillMaxWidth())
                        Say(m.name, Type.headline, lines = 1)
                    }
                    CreditLine(m)
                }
                Box(Modifier.fillMaxWidth().height(1.dp).background(l.line))
            }
        }
    }
}

// ---- a chain's channel and keys ----

@Composable
fun ChainSettings(store: RackStore, chain: RackChain, close: () -> Unit) {
    val l = look
    var name by remember { mutableStateOf(TextFieldValue(chain.name)) }
    var channel by remember { mutableIntStateOf(chain.channel) }
    var lo by remember { mutableIntStateOf(chain.keyLo) }; var hi by remember { mutableIntStateOf(chain.keyHi) }
    var vlo by remember { mutableIntStateOf(chain.velLo) }; var vhi by remember { mutableIntStateOf(chain.velHi) }
    var transpose by remember { mutableIntStateOf(chain.transpose) }
    var menu by remember { mutableStateOf(false) }
    val line: @Composable () -> Unit = { Box(Modifier.fillMaxWidth().padding(start = 14.dp).height(1.dp).background(l.line)) }
    PungSheet(chain.name, close, confirm = "Done" to {
        close()
        store.set(chain.id, "name" to name.text, "channel" to channel, "key_lo" to lo, "key_hi" to hi, "vel_lo" to vlo, "vel_hi" to vhi, "transpose" to transpose)
    }) {
        Column(Modifier.verticalScroll(rememberScrollState()).padding(vertical = 8.dp)) {
            FormGroup("Name") { Field(name, { name = it }, "Name", Modifier.fillMaxWidth().padding(14.dp)) }
            FormGroup(foot = { Say("The chain plays what arrives on this channel. Each chain on its own channel: one keyboard part each.", Type.footnote, l.muted) }) {
                val words = if (channel < 0) "Any" else "${channel + 1}"
                Row(Modifier.fillMaxWidth().heightIn(min = 52.dp).press { menu = true }.clearAndSetSemantics { contentDescription = "MIDI channel"; stateDescription = words; role = Role.DropdownList; onClick { menu = true; true } }.padding(horizontal = 14.dp), verticalAlignment = Alignment.CenterVertically) {
                    Say("MIDI channel", modifier = Modifier.weight(1f)); Say(words, Type.body, l.sound); Sym(Icons.Outlined.UnfoldMore, 18.dp, l.sound)
                    PungMenu(menu, { menu = false }) { (-1..15).map { MenuItem(if (it < 0) "Any" else "${it + 1}", checked = it == channel) { channel = it } } }
                }
            }
            FormGroup("Keys") {
                Stepper("Lowest", lo, 0..hi, RackText.note(lo)) { lo = it }; line()
                Stepper("Highest", hi, lo..127, RackText.note(hi)) { hi = it }; line()
                Stepper("Transpose", transpose, -48..48, "${if (transpose > 0) "+" else ""}$transpose semitones") { transpose = it }
            }
            FormGroup("Velocity") { Stepper("Softest", vlo, 1..vhi, "$vlo") { vlo = it }; line(); Stepper("Hardest", vhi, vlo..127, "$vhi") { vhi = it } }
        }
    }
}

// ---- the rack saved under a name ----

/**
 * the rack's own name offered (saving under it again keeps it up to date), what is kept already listed (a press takes its
 * name), and said before Save when a name would replace another rack
 */
@Composable
fun RackKeepSheet(store: RackStore, close: () -> Unit) {
    val l = look
    var name by remember { mutableStateOf(TextFieldValue("")) }
    var kept by remember { mutableStateOf(emptyList<String>()) }
    var empty by remember { mutableStateOf(false) }   // Save was pressed with no name: said under the field
    val focus = remember { FocusRequester() }
    val own = RackStore.fileName(store.doc?.name ?: "")
    val file = RackStore.fileName(name.text)
    val replaces = file.isNotEmpty() && file != own && file in kept
    fun put(s: String) { name = TextFieldValue(s, TextRange(s.length)); empty = false }
    fun save() { if (file.isEmpty()) { empty = true; focus.requestFocus() } else { close(); store.keep(name.text.trim()) } }
    LaunchedEffect(Unit) {
        kept = store.keptNames().sortedWith(String.CASE_INSENSITIVE_ORDER)
        val n = store.doc?.name ?: ""
        put(if (n.isNotEmpty() && n != "Pung Rack") n else {   // (none of its own: its first Sound's, never one kept already)
            val base = store.chains.firstNotNullOfOrNull { it.instrument?.name }?.let { "$it rack" } ?: "My rack"
            generateSequence(1) { it + 1 }.map { if (it == 1) base else "$base $it" }.first { RackStore.fileName(it) !in kept }
        })
        delay(100)
        runCatching { focus.requestFocus() }
    }
    PungSheet("Save the rack", close) {
        Column(Modifier.verticalScroll(rememberScrollState()).padding(vertical = 8.dp)) {
            FormGroup(foot = {
                if (replaces) Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) { Sym(Icons.Outlined.WarningAmber, 18.dp, l.warn); Say("A rack named “$file” is kept already. Saving replaces it, here and on your other Pungs.", Type.footnote, l.warn) }
                else Say(if (empty) "Give the rack a name." else "Every chain, every sound and the mixer, kept as a stack. It opens again exactly as it stands, here and on your other Pungs.", Type.footnote, l.fg)
            }) { Field(name, { name = it; empty = false }, "Name", Modifier.fillMaxWidth().padding(14.dp), ::save, focus = focus) }
            PressButton(if (replaces) "Replace" else "Save", kind = Look3.Strong, modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp), style = Type.headline, height = 48.dp, fill = if (replaces) l.warn else l.sound, on = ::save)
            if (kept.isNotEmpty()) FormGroup("Kept on this device") {
                kept.forEachIndexed { i, k ->
                    if (i > 0) Box(Modifier.fillMaxWidth().padding(start = 14.dp).height(1.dp).background(l.line))
                    Row(Modifier.fillMaxWidth().heightIn(min = 48.dp).press("Takes its name") { put(k) }.padding(horizontal = 14.dp), verticalAlignment = Alignment.CenterVertically) { Say(k, modifier = Modifier.weight(1f)); if (k == own) Say("this rack", Type.footnote, l.muted) }
                }
            }
        }
    }
}

/** another name for a sound that is saved already: nothing is lost by leaving */
@Composable
fun NameSheet(was: String, close: () -> Unit, named: (String) -> Unit) {
    var name by remember { mutableStateOf(TextFieldValue(was, TextRange(0, was.length))) }   // (all of it chosen: the first letter typed replaces it)
    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { delay(100); runCatching { focus.requestFocus() } }
    fun done() { val to = name.text.trim(); close(); if (to.isNotEmpty() && to != was) named(to) }
    PungSheet("Name the sound", close) {
        Column(Modifier.verticalScroll(rememberScrollState()).padding(vertical = 8.dp)) {
            FormGroup { Field(name, { name = it }, "Name", Modifier.fillMaxWidth().padding(14.dp), ::done, focus = focus) }
            PressButton("Rename", kind = Look3.Strong, modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp), style = Type.headline, height = 48.dp, on = ::done)
        }
    }
}
