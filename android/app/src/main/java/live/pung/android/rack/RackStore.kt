// The Pung Rack's native face on Android: what it shows comes from Pung in this process, the same calls the Rack's page
// makes (src/rackweb.go, src/rackstack.go), as the iPad's RackStore.swift asks them: the rack as it stands, what moves (levels, keys
// held, load) ten times a second, the instruments that may stand in a chain. Nothing about an instrument is decided here.
package live.pung.android.rack

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import live.pung.android.Pung
import live.pung.android.Reply
import org.json.JSONArray
import org.json.JSONObject
import java.text.Normalizer
import java.util.Locale
import kotlin.math.abs
import kotlin.math.roundToInt

data class RackDevice(
    val id: Int,
    val n: Int,            // the device number the rest of Pung's API knows it by (-1: not made yet)
    val module: String,
    val kind: String,      // midi_fx | instrument | audio_fx
    val name: String,
    val bypass: Boolean,
    val sound: String?,
)

data class RackChain(
    val id: Int, val name: String, val devices: List<RackDevice>, val channel: Int /* -1: any */,
    val keyLo: Int, val keyHi: Int, val velLo: Int, val velHi: Int, val transpose: Int,
    val gainDb: Double, val pan: Double, val mute: Boolean, val solo: Boolean, val limiter: Boolean?,
) {
    val instrument: RackDevice? get() = devices.firstOrNull { it.kind == "instrument" }
    /** the device whose strip shows: the one chosen, else the instrument, else the first */
    fun device(shown: Int?): RackDevice? = devices.firstOrNull { it.id == shown } ?: instrument ?: devices.firstOrNull()
}

/** what a press on Save did (src/quicksave.go), in Pung's own words, and the buttons that follow, as Pung says them: rename, copy, both or undo, and its words */
data class SavedSound(val n: Int, val name: String, val how: String, val says: String, val next: List<Pair<String, String>>) { val at: Long = System.nanoTime() }

data class RackDoc(val name: String?, val tempo: Double?, val chains: List<RackChain>, val master: RackChain?)

/** a key struck into the rack, whatever the zones (src/rack.go, playedKey): a zone is set by playing (RackKeys) */
data class Played(val n: Long, val key: Int)

/** credits: who did what for it (Credits.kt); maker: the same in a line, for one whose credits nobody knows */
data class RackModule(val module: String, val name: String, val kind: String, val tags: String?, val maker: String?,
                      val credits: List<RackCredit> = emptyList(), val creditNote: String? = null, val version: String? = null, val license: String? = null,
                      /** pung.live has a page of it, with its licence and its source code */ val page: Boolean = false) {
    val id: String get() = "$module/$kind"
}

/** the three kinds, in the words a player reads (CLAUDE.md, "Words": Sound, Audio FX, MIDI FX) */
enum class RackKind(val raw: String, val title: String) {
    Midi("midi_fx", "MIDI FX"), Sound("instrument", "Sound"), Audio("audio_fx", "Audio FX");
    companion object { fun of(raw: String) = entries.firstOrNull { it.raw == raw } }
}

private fun JSONObject.str(k: String): String? = if (isNull(k)) null else optString(k)
private fun JSONObject.dbl(k: String, d: Double = 0.0) = optDouble(k, d).let { if (it.isNaN()) d else it }
internal fun <T> JSONArray?.each(f: (JSONObject) -> T): List<T> = if (this == null) emptyList() else (0 until length()).mapNotNull { optJSONObject(it) }.map(f)

internal object RackJson {
    fun device(o: JSONObject) = RackDevice(o.getInt("id"), o.optInt("n", -1), o.optString("module"), o.optString("kind"),
        o.optString("name"), o.optBoolean("bypass"), o.str("sound"))

    fun chain(o: JSONObject) = RackChain(o.optInt("id"), o.optString("name"), o.optJSONArray("devices").each(::device),
        o.optInt("channel", -1), o.optInt("key_lo", 0), o.optInt("key_hi", 127), o.optInt("vel_lo", 1), o.optInt("vel_hi", 127),
        o.optInt("transpose"), o.dbl("gain_db"), o.dbl("pan"), o.optBoolean("mute"), o.optBoolean("solo"),
        if (o.has("limiter")) o.optBoolean("limiter") else null)

    fun doc(o: JSONObject) = RackDoc(o.str("name"), if (o.has("tempo")) o.dbl("tempo") else null,
        o.optJSONArray("chains").each(::chain), o.optJSONObject("master")?.let(::chain))

    fun module(o: JSONObject) = RackModule(o.optString("module"), o.optString("name"), o.optString("kind"), o.str("tags"), o.str("maker"),
        o.optJSONArray("credits").each { c -> RackCredit(c.optString("name"), c.optJSONArray("roles")?.let { r -> List(r.length()) { r.optString(it) } } ?: emptyList(), c.str("of")) },
        o.str("credit_note"), o.str("version"), o.str("license"), o.optBoolean("page"))
}

@Stable
class RackStore(val base: String = "/api/rack", private val scope: CoroutineScope) {
    /** the instrument shown over the whole screen, on its side (LargePanel): a phone's */
    var large by mutableStateOf<RackDevice?>(null)
    var doc by mutableStateOf<RackDoc?>(null); private set
    var levels by mutableStateOf(emptyMap<Int, Double>()); private set        // chain id -> its meter now (0..1)
    var heldKeys by mutableStateOf(emptyMap<Int, List<Int>>()); private set   // chain id -> which keys it holds now
    var struck by mutableStateOf(emptyList<Played>()); private set            // the keys struck lately, oldest first
    var masterLevel by mutableStateOf(0.0); private set
    var load by mutableStateOf(0.0); private set
    var modules by mutableStateOf(emptyList<RackModule>()); private set
    /** the chain shown on the right */
    var selection by mutableStateOf<Int?>(null)
    /** what Pung refused last, said where the player looks (cleared by the next thing that works) */
    var problem by mutableStateOf<String?>(null)
    /** a long change under way ("Adding Braids"): said while it runs */
    var doing by mutableStateOf<String?>(null); private set
    /** a short word that something worked, gone after a few seconds */
    var told by mutableStateOf<String?>(null); private set
    /** a chain just made with its Sound, for the Rack to go into it */
    var arrived by mutableStateOf<Int?>(null)
    /** the device to show when a chain opens next (pressed in the overview); taken once by the chain's view */
    var wanted by mutableStateOf<Int?>(null)
    fun takeWanted(): Int? = wanted.also { wanted = null }

    /** whether this Pung is in a player's account (Sync.kt keeps it) */
    var inAccount: () -> Boolean = { false }

    private var gen = Long.MIN_VALUE
    private var loop: Job? = null

    val chains: List<RackChain> get() = doc?.chains ?: emptyList()
    val ready: Boolean get() = doc != null
    fun chain(id: Int?): RackChain? = chains.firstOrNull { it.id == id }
    fun module(id: String): RackModule? = modules.firstOrNull { it.module == id }

    /** starts reading (while shown); stop when the app goes */
    fun start() {
        if (loop?.isActive == true) return
        loop = scope.launch { while (isActive) { tick(); delay(if (doc == null) 400 else 100) } }
    }
    fun stop() { loop?.cancel(); loop = null }

    // ---- reading ----

    private suspend fun ask(method: String, path: String, body: ByteArray? = null): Reply = withContext(Dispatchers.IO) { Pung.call(method, path, body).also { if (it.ok) it.json } }
    private suspend fun get(path: String): JSONObject? = ask("GET", path).takeIf { it.ok }?.json

    internal suspend fun tick() {
        val m = get("$base/moving") ?: return
        val lv = HashMap<Int, Double>(); val hk = HashMap<Int, List<Int>>()
        m.optJSONArray("chains").each { c ->
            val id = c.getInt("id")
            lv[id] = c.optDouble("meter", 0.0)
            hk[id] = c.optJSONArray("held").let { a -> if (a == null) emptyList() else (0 until a.length()).map(a::getInt) }
        }
        // (a state set to what it was wakes nothing: Compose compares)
        levels = lv; heldKeys = hk
        struck = m.optJSONArray("played").each { Played(it.optLong("n"), it.optInt("key")) }
        masterLevel = m.optDouble("master", 0.0)
        load = m.optJSONObject("load")?.optDouble("share", 0.0) ?: 0.0
        val g = m.optLong("gen")
        if (g != gen || doc == null) { gen = g; refresh() }
        if (modules.isEmpty() && doc != null) get("$base/modules")?.let { modules = it.optJSONArray("modules").each(RackJson::module) }
    }

    suspend fun refresh() {
        val d = get(base) ?: return
        doc = RackJson.doc(d)
        if (chain(selection) == null) selection = chains.firstOrNull()?.id
    }

    // ---- changing ----

    /** one change of the rack: said while it runs if it is a long one, its refusal said after, the rack read again */
    private suspend fun change(say: String?, method: String, path: String, fields: Map<String, Any?> = emptyMap(), at: String = base): JSONObject? {
        if (say != null) { if (doing != null) return null; doing = say }   // (one long change at a time)
        try {
            val r = ask(method, at + path, JSONObject(fields).toString().toByteArray())
            if (!r.ok) {
                problem = r.json.optString("error").ifEmpty { if (r.code == 0) "Pung is still starting." else "That did not work (${r.code})." }
                return null
            }
            problem = null
            refresh()
            return r.json
        } finally { if (say != null) doing = null }
    }

    private fun go(f: suspend () -> Unit) { scope.launch { f() } }

    fun set(chain: Int, vararg fields: Pair<String, Any>) = go { change(null, "POST", "/chains/$chain", mapOf(*fields)) }
    fun setMaster(vararg fields: Pair<String, Any>) = set(0, *fields)

    /** a new chain, with an instrument when one is given; it is shown at once */
    fun newChain(module: RackModule? = null) = go {
        val before = chains.map { it.id }.toSet()
        change(module?.let { "Adding ${it.name}" } ?: "Adding a chain", "POST", "/chains", mapOf("module" to (module?.module ?: "")))
        chains.firstOrNull { it.id !in before }?.let { selection = it.id; if (module != null) arrived = it.id }
    }

    fun add(m: RackModule, to: Int, arrive: Boolean = false) = go {
        if (change("Adding ${m.name}", "POST", "/chains/$to/devices", mapOf("module" to m.module, "kind" to m.kind)) != null && arrive) arrived = to
    }

    fun remove(d: RackDevice) = go { change("Removing ${d.name}", "DELETE", "/devices/${d.id}") }
    fun bypass(d: RackDevice, on: Boolean) = go { change(null, "POST", "/devices/${d.id}", mapOf("bypass" to on)) }
    fun move(d: RackDevice, to: Int) = go { change(null, "POST", "/devices/${d.id}", mapOf("to" to to)) }
    fun move(chain: Int, to: Int) = go { change(null, "POST", "/chains/$chain", mapOf("to" to to)) }
    fun delete(chain: Int) = go { change("Removing the chain", "DELETE", "/chains/$chain") }

    /** a second of a chain, right after it, sounding as it does; it is shown at once */
    fun duplicate(chain: Int) = go {
        val r = change("Duplicating ${this.chain(chain)?.name ?: "the chain"}", "POST", "/chains/$chain/duplicate")
        if (r != null && r.has("id")) selection = r.getInt("id")
    }

    // ---- keeping the rack: the stack it is (src/rackstack.go, saveAs), in the library its player's other Pungs share ----

    /** the names of the racks kept here (their file names, which is what saving under a name writes) */
    suspend fun keptNames(): List<String> = get("$base/saved")?.optJSONArray("saved").each { it.optString("file") }

    fun keep(name: String) = go {
        val r = change("Saving the rack", "POST", "/saved", mapOf("name" to name)) ?: return@go
        val kept = r.optString("name").ifEmpty { name }
        say(if (inAccount()) "“$kept” is saved, here and on your other Pungs" else "“$kept” is saved")
    }

    // ---- an instrument's sound kept, in one press (src/quicksave.go): Pung names it; its name and the way back come after ----

    /** the last save, while something can be done about it */
    var saved by mutableStateOf<SavedSound?>(null)
    private var saving = false

    fun saveSound(n: Int, again: Boolean = false, done: () -> Unit = {}) = sound(n, "quicksave", mapOf("again" to again), done)
    /** the save taken back; both: what was saved over is as it was, and this sound stands beside it */
    fun unsave(n: Int, both: Boolean = false) = sound(n, "unsave", mapOf("both" to both))
    private fun sound(n: Int, what: String, fields: Map<String, Any?>, done: () -> Unit = {}) = go {
        if (saving) return@go   // (a double tap is one save)
        saving = true
        try {
            val r = change(null, "POST", "/$n/sounds/$what", fields, "/api/devices") ?: return@go
            saved = SavedSound(n, r.optString("name"), r.optString("how"), r.optString("says"), r.optJSONArray("next").each { it.optString("do") to it.optString("says") })
            done()
        } finally { saving = false }
    }
    fun renameSound(n: Int, name: String, to: String) = sound(n, "rename", mapOf("name" to name, "to" to to))

    private var saying = 0
    fun say(s: String) {
        told = s
        val n = ++saying
        go { delay(4000); if (n == saying) told = null }
    }

    /** a key on the docked keyboard: by its chain, or by the rack's zones (chain 0) */
    fun note(key: Int, on: Boolean) {
        val b = """{"note":$key,"velocity":${if (on) 100 else 0},"chain":${selection ?: 0}}""".toByteArray()
        keys.execute { Pung.call("POST", "$base/note", b) }
    }

    companion object {
        /** the keys go in the order they were pressed, one thread for them all */
        private val keys = java.util.concurrent.Executors.newSingleThreadExecutor { r -> Thread(r, "pung-keys").apply { isDaemon = true; priority = Thread.MAX_PRIORITY } }

        /** what saving under this name writes (src/rackstack.go, rackFileName): the replace question asks about that file */
        fun fileName(name: String): String {
            var out = Normalizer.normalize(name.trim(), Normalizer.Form.NFC).map { if (it.isLetterOrDigit() || it in " -_()'&.") it else '-' }.joinToString("")
            out = out.trim(' ', '.', '-')
            return if (out.length > 80) out.take(80).trim() else out
        }
    }
}

// ---- how the rack's facts read ----

object RackText {
    private val names = listOf("C", "C♯", "D", "D♯", "E", "F", "F♯", "G", "G♯", "A", "A♯", "B")
    /** a key as a player names it (C3 is 60, as Ableton has it) */
    fun note(n: Int): String = names[Math.floorMod(n, 12)] + (n / 12 - 2)

    fun keys(lo: Int, hi: Int) = if (lo == 0 && hi == 127) "all keys" else "${note(lo)}–${note(hi)}"
    fun zone(c: RackChain): String = (if (c.channel < 0) "Any channel" else "Ch ${c.channel + 1}") + " · " + keys(c.keyLo, c.keyHi)

    fun db(v: Double): String =
        if (v <= -60) "−∞ dB" else ((if (v < 0) "−" else "") + String.format(Locale.ROOT, "%.1f dB", abs(v))).replace(".0 dB", " dB")
    fun pan(v: Double): String = if (abs(v) < 0.01) "C" else (if (v < 0) "L" else "R") + (abs(v) * 50).roundToInt()
    fun bpm(v: Double): String = String.format(Locale.ROOT, "%.0f BPM", v)

    /** what TalkBack says of a chain */
    fun spoken(c: RackChain): String = buildString {
        append("${c.name}, ${zone(c)}, level ${db(c.gainDb)}")
        c.instrument?.let { append(", ${it.name}") }
        if (c.mute) append(", muted")
        if (c.solo) append(", solo")
    }
}
