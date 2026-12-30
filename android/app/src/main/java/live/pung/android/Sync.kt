// Pung Sync on Android (ios/app/Sync.swift, ios/shared/Rack/SyncMark.swift): joining the player's account with one
// sign-in, and keeping how it stands where the player looks. The synchronizing itself is Pung's own peer tier, the same on
// every Pung.
package live.pung.android

import android.app.Activity
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.net.Uri
import android.util.Base64
import android.util.Log
import androidx.browser.customtabs.CustomTabsIntent
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.CloudDone
import androidx.compose.material.icons.outlined.CloudOff
import androidx.compose.material.icons.outlined.CloudQueue
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import live.pung.android.rack.*
import org.json.JSONObject

const val JOIN_SCHEME = "live.pung.android"

// ---- joining ----

object SyncJoin {
    sealed interface Step
    data object Idle : Step
    data object SigningIn : Step
    data object Explaining : Step
    data object Joining : Step
    data class Joined(val name: String) : Step
    data class Failed(val why: String) : Step

    var step by mutableStateOf<Step>(Idle); private set
    private var handed: JSONObject? = null
    /** called once this Pung is in the account (the page is read anew: Setup shows the deployments) */
    var onJoined: () -> Unit = {}

    /** a staging copy of pung.live, for a test's build only */
    private val site = "https://pung.live"

    /** one tap: pung.live's own sign-in, in the player's browser. The page adds this Pung to the account and hands back the grant (connect.html). */
    fun start(a: Activity, scope: CoroutineScope) { scope.launch {
        // who this Pung is, for the account (its certificate's fingerprint)
        val me = withContext(Dispatchers.IO) { Pung.call("GET", "/api/peers/identity") }
        val fp = me.json.optString("id")
        if (!me.ok || fp.isEmpty()) { step = Failed("Pung is still starting. Try again in a moment."); return@launch }
        val u = Uri.parse("$site/connect.html").buildUpon().appendQueryParameter("app", "android").appendQueryParameter("id", fp)
            .appendQueryParameter("name", Pung.deviceName(a)).appendQueryParameter("back", JOIN_SCHEME).build()
        step = SigningIn
        // (kept: Android may end the app while the browser is in front)
        a.prefs().edit().putLong("join.asked", System.currentTimeMillis()).apply()
        runCatching { CustomTabsIntent.Builder().setShareState(CustomTabsIntent.SHARE_STATE_OFF).build().launchUrl(a, u) }
            .onFailure { step = Failed("The sign-in could not be opened: this device has no browser.") }
    } }

    /** the browser came back: live.pung.android://joined#<base64url of {grant, deployments, name}>. Only after a sign-in asked for here. */
    fun cameBack(c: Context, u: Uri) {
        val asked = c.prefs().getLong("join.asked", 0)
        if (System.currentTimeMillis() - asked > 60 * 60_000) { Log.w("pung", "sync: a sign-in nobody asked for, left alone"); return }
        c.prefs().edit().remove("join.asked").apply()
        val doc = runCatching { JSONObject(String(Base64.decode(u.encodedFragment ?: "", Base64.URL_SAFE), Charsets.UTF_8)) }.getOrNull()
        if (doc == null || !doc.has("grant")) { step = Failed("pung.live gave nothing back. Try again."); return }
        handed = doc
        step = Explaining
    }

    /** back in the app with nothing handed over: the sign-in was left */
    fun resumed() { if (step == SigningIn) step = Idle }

    fun join(scope: CoroutineScope) {
        val doc = handed ?: run { step = Idle; return }
        step = Joining
        scope.launch {
            val body = JSONObject().put("grant", doc.get("grant")).put("deployments", doc.opt("deployments")).put("name", doc.opt("name")).toString().toByteArray()
            val r = withContext(Dispatchers.IO) { Pung.call("POST", "/api/peers/register", body) }
            // (in the account, with other Pungs or alone: an account's first Pung has nobody to be in step with yet)
            if (r.ok && (r.json.optBoolean("in_account") || r.json.optBoolean("registered"))) {
                handed = null
                step = Joined(doc.optString("name").ifEmpty { "your account" })
                onJoined(); SyncMonitor.look()
            } else step = Failed(r.json.optString("error").ifEmpty { "This device could not join (${r.code})." })
        }
    }

    fun cancel() { handed = null; step = Idle }
}

/** what joining does, in one sentence, and nothing else to decide; how it ended */
@Composable
fun SyncSheets(scope: CoroutineScope) {
    val l = look
    when (val s = SyncJoin.step) {
        SyncJoin.Explaining, SyncJoin.Joining -> PungSheet("Pung Sync", {}, dismissable = false) {
            Column(Modifier.padding(28.dp), Arrangement.spacedBy(18.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) { Sym(Icons.Outlined.CheckCircle, 22.dp, l.audio); Say("Signed in", Type.headline, l.audio) }
                Say("One more thing", Type.largeTitle)
                Say("This device now keeps your presets, stacks, racks and instrument files in step with your other Pungs on this Wi-Fi.")
                PressButton(if (s == SyncJoin.Joining) "Joining…" else "Continue", kind = Look3.Strong, modifier = Modifier.fillMaxWidth(), height = 48.dp, enabled = s == SyncJoin.Explaining) { SyncJoin.join(scope) }
                PressButton("Not now", kind = Look3.Plain, modifier = Modifier.fillMaxWidth(), enabled = s == SyncJoin.Explaining) { SyncJoin.cancel() }
            }
        }
        is SyncJoin.Joined -> Told("In step", "This device is in ${s.name}'s account. Your presets, stacks, racks and instrument files are in step between your own Pungs.")
        is SyncJoin.Failed -> Told("Not joined", s.why)
        else -> {}
    }
}

@Composable
private fun Told(title: String, words: String) = PungSheet(title, SyncJoin::cancel, 440.dp) {
    Column(Modifier.padding(20.dp), Arrangement.spacedBy(16.dp)) { Say(words, Type.callout); PressButton("OK", kind = Look3.Strong, modifier = Modifier.fillMaxWidth(), on = SyncJoin::cancel) }
}

// ---- how it stands ----

/** the peer tier's state, read from Pung every few seconds while the app is in front */
object SyncMonitor {
    data class State(val registered: Boolean = false, val on: Boolean = false, val peers: List<Pair<String, String>> = emptyList(), val doing: String? = null)
    var state by mutableStateOf(State()); internal set
    private var loop: Job? = null
    lateinit var scope: CoroutineScope

    private val inStep get() = state.peers.count { it.second == "in step" || it.second == "calls" }
    val summary: String get() = with(state) { when {
        !registered -> "Not in step"
        !on -> "Switched off"
        doing != null -> "Bringing in"
        peers.isEmpty() -> "In your account"   // (its first Pung: the others join when they sign in)
        inStep == peers.size -> "In step"
        inStep > 0 -> "$inStep of ${peers.size} in step"
        else -> "Reaching"
    } }
    /** files are on their way: the screen stays lit meanwhile (Android takes the network from an app as the phone is locked) */
    val busy: Boolean get() = state.registered && state.on && (state.doing != null || state.peers.any { it.second == "syncing" })
    val outOfReach: Boolean get() = state.registered && state.on && state.doing == null && inStep < state.peers.size
    val icon: ImageVector get() = when {
        !state.registered || !state.on -> Icons.Outlined.CloudOff
        state.doing != null -> Icons.Outlined.Sync
        outOfReach -> Icons.Outlined.CloudQueue
        else -> Icons.Outlined.CloudDone
    }

    fun start() {
        if (loop?.isActive == true) return
        scope.launch(Dispatchers.IO) { Pung.call("POST", "/api/peers/look") }   // (back in front: the others are called now)
        loop = scope.launch { while (isActive) { read(); delay(5000) } }
    }
    fun stop() { loop?.cancel(); loop = null }
    fun look() { scope.launch { read() } }

    private suspend fun read() { ask()?.let { state = it } }
    internal suspend fun ask(): State? = withContext(Dispatchers.IO) {
        val r = Pung.call("GET", "/api/peers")
        if (!r.ok) null else r.json.let { o -> State(o.optBoolean("in_account", o.optBoolean("registered")), o.optBoolean("on"),
            o.optJSONArray("peers").each { it.optString("name", "?") to it.optString("state") }, o.optJSONObject("doing")?.optString("name")) }
    }
}

/** the mark: a symbol and its words; a press opens Setup's Sharing */
@Composable
fun SyncMark(open: () -> Unit, modifier: Modifier = Modifier, small: Boolean = false) {
    val words = SyncMonitor.summary
    Row(modifier.heightIn(min = 44.dp).widthIn(min = 44.dp).press(on = open).clearAndSetSemantics { contentDescription = "Pung Sync: $words"; role = Role.Button; onClick("Opens Setup's sharing") { open(); true } },
        Arrangement.spacedBy(8.dp, if (small) Alignment.CenterHorizontally else Alignment.Start), Alignment.CenterVertically) {
        Sym(SyncMonitor.icon, 20.dp); if (!small) Say(words, Type.subheadline)
    }
}

// ---- in the background ----

/** now and then, a round with the player's other Pungs: Pung is up in this process (started for this), its peers loop runs by itself; this waits while it brings anything in */
class SyncJob : JobService() {
    private var work: Job? = null
    override fun onStartJob(p: JobParameters): Boolean {
        work = SyncMonitor.scope.launch(Dispatchers.IO) {
            val end = System.currentTimeMillis() + 60_000
            delay(3000)
            while (isActive && System.currentTimeMillis() < end) {
                val s = SyncMonitor.ask()
                if (s != null && (!s.registered || (s.doing == null && s.peers.any { it.second == "in step" }))) break
                delay(1000)
            }
            jobFinished(p, false)
        }
        return true
    }
    override fun onStopJob(p: JobParameters): Boolean { work?.cancel(); return false }

    companion object {
        fun plan(c: Context) {
            val js = c.getSystemService(JobScheduler::class.java) ?: return
            if (js.getPendingJob(1) != null) return
            js.schedule(JobInfo.Builder(1, ComponentName(c, SyncJob::class.java)).setPeriodic(30 * 60_000L).setRequiredNetworkType(JobInfo.NETWORK_TYPE_UNMETERED).setRequiresBatteryNotLow(true).build())
        }
    }
}
