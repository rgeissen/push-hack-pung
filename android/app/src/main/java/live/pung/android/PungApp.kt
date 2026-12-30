// The Pung app on Android (docs/PUNG-ANDROID.md): the Pung Rack playing without a host, as the iPad's app is
// (ios/app/PungApp.swift). Pung runs in this process; the device's audio output plays the Rack, every MIDI keyboard it has
// plays its chains, and the window is the Rack with the sections of Pung's own page beside it.
package live.pung.android

import android.app.Activity
import android.app.Application
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.Uri
import android.os.Bundle
import android.os.IBinder
import android.util.Log
import android.webkit.ValueCallback
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import live.pung.android.rack.*

class PungApp : Application() {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    lateinit var store: RackStore; private set
    lateinit var moment: LaunchMoment

    override fun onCreate() {
        super.onCreate()
        Faceplates.read(this)
        moment = LaunchMoment.decide(this)
        store = RackStore(scope = scope).apply { inAccount = { SyncMonitor.state.registered } }
        SyncMonitor.scope = scope
        // (Pung is up for whatever woke the process: the player's window, another app's MIDI, a background round)
        Thread({
            Pung.start(this)
            NetworkFacts.start(this)
            Midi(this).start()
            if (wanted) Pung.soundOn()
        }, "pung-start").start()
        SyncJob.plan(this)
    }

    @Volatile private var wanted = false
    /** the Rack sounds from now on (asked while Pung still wakes: as soon as it is up) */
    fun play() { wanted = true; sound() }
    fun silence() { wanted = false; sound() }
    /** the output as it is wanted by now, one at a time: left and opened again at once, on and off came in either order */
    private val sounding = kotlinx.coroutines.sync.Mutex()
    private fun sound() { scope.launch(Dispatchers.IO) {
        sounding.lock()
        try {
            if (!wanted) Pung.call("POST", "/api/rack/panic")
            if (wanted) Pung.soundOn() else Pung.soundOff()
        } finally { sounding.unlock() }
    } }

    /**
     * "Run in background", in Setup (off unless the player says so; the owner, 2026-12-22). Pung's settings hold it; kept here
     * too, since the window asks as it comes and goes and Pung may still be waking then.
     */
    private val kept by lazy { getSharedPreferences("app", MODE_PRIVATE) }
    val runsInBackground: Boolean get() = kept.getBoolean("background", false)
    fun background(on: Boolean) {
        kept.edit().putBoolean("background", on).apply()
        if (on) PlayingService.start(this) else PlayingService.stop(this)
    }
    /** the window is there: the Rack sounds; and with a notice, as Android wants it, where it is to play on without it */
    fun shown() { if (runsInBackground) PlayingService.start(this) else play() }
    /** the window went: silent, unless its player wants it to play on or another app plays it */
    fun left() { if (!runsInBackground && !PungMidiService.playing) silence() }
}

/**
 * keeps the Rack sounding while another app is in front, where its player switched "Run in background" on (Setup): a notice
 * with Stop, as Android wants it. A rack that has been silent for ten minutes with nobody looking is let rest.
 */
class PlayingService : Service() {
    private val app get() = application as PungApp
    private var watch: Job? = null
    override fun onBind(i: Intent?): IBinder? = null

    override fun onStartCommand(i: Intent?, flags: Int, id: Int): Int {
        if (i?.action == STOP) { end(); return START_NOT_STICKY }
        if (i?.action == OFF) { stopForeground(STOP_FOREGROUND_REMOVE); stopSelf(); return START_NOT_STICKY }   // (switched off with the window there: it plays on)
        getSystemService(NotificationManager::class.java).createNotificationChannel(NotificationChannel("playing", "The Rack plays", NotificationManager.IMPORTANCE_LOW).apply { setShowBadge(false) })
        fun to(x: Intent) = x.setPackage(packageName)
        val open = PendingIntent.getActivity(this, 0, to(Intent(this, MainActivity::class.java)), PendingIntent.FLAG_IMMUTABLE)
        val stop = PendingIntent.getService(this, 1, to(Intent(this, PlayingService::class.java).setAction(STOP)), PendingIntent.FLAG_IMMUTABLE)
        val n = Notification.Builder(this, "playing").setSmallIcon(R.drawable.ic_mark).setContentTitle("Pung Rack").setContentText("Playing. MIDI keyboards and other apps reach it.")
            .setContentIntent(open).setOngoing(true).addAction(Notification.Action.Builder(null, "Stop", stop).build()).build()
        startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)
        app.play()
        if (watch?.isActive != true) watch = app.scope.launch {
            var quiet = 0
            while (isActive) {
                delay(10_000)
                val m = if (MainActivity.shown || PungMidiService.playing) null else kotlinx.coroutines.withContext(Dispatchers.IO) { Pung.call("GET", "/api/rack/moving") }
                quiet = if (m != null && m.ok && m.json.optDouble("master", 0.0) < 0.0005) quiet + 1 else 0
                if (quiet >= 60) end()
            }
        }
        return START_NOT_STICKY
    }

    private fun end() { app.silence(); stopForeground(STOP_FOREGROUND_REMOVE); stopSelf() }
    override fun onTaskRemoved(i: Intent?) = end()   // (the player swiped the app away)
    override fun onDestroy() { watch?.cancel(); super.onDestroy() }

    companion object {
        private const val STOP = "live.pung.android.STOP"
        private const val OFF = "live.pung.android.OFF"
        fun stop(c: Context) { runCatching { c.startService(Intent(c, PlayingService::class.java).setAction(OFF)) } }
        fun start(c: Context) = runCatching { c.startForegroundService(Intent(c, PlayingService::class.java)) }.onFailure { Log.w("pung", "the Rack cannot play in the background: $it") }
    }
}

class MainActivity : ComponentActivity() {
    private val app get() = application as PungApp
    private var picked: ValueCallback<Array<Uri>>? = null
    private lateinit var page: PageHost
    private val picker = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
        val d = r.data.takeIf { r.resultCode == Activity.RESULT_OK }
        val clip = d?.clipData
        picked?.onReceiveValue(if (clip != null) Array(clip.itemCount) { clip.getItemAt(it).uri } else d?.data?.let { arrayOf(it) })
        picked = null
    }

    // the player's appearance, on everything of this window: what is drawn here and the page in its web views
    override fun attachBaseContext(c: Context) = super.attachBaseContext(Appearance.of(c).on(c))

    override fun onCreate(b: Bundle?) {
        super.onCreate(b)
        val clear = android.graphics.Color.TRANSPARENT
        val dark = resources.configuration.isNightModeActive
        val bars = if (dark) SystemBarStyle.dark(clear) else SystemBarStyle.light(clear, clear)
        enableEdgeToEdge(bars, bars)
        page = PageHost(this, { i, done ->
            picked?.onReceiveValue(null); picked = done
            runCatching { picker.launch(i) }.onFailure { picked = null }.isSuccess
        }, { app.background(it) }) { SyncJoin.start(this, app.scope) }
        SyncJoin.onJoined = { page.reload() }
        if (b == null) came(intent)
        app.scope.launch { snapshotFlow { SyncMonitor.busy }.collect { lit(it) } }.also { lighting = it }
        setContent { PungTheme { AppRoot(app.store, page, app.moment, app.scope, openAt, { app.moment = LaunchMoment.Ordinary }) { a -> Appearance.keep(this, a); recreate() } } }
    }

    private val openAt = mutableStateOf<Section?>(null)
    override fun onNewIntent(i: Intent) { super.onNewIntent(i); came(i) }
    private fun came(i: Intent?) {
        val u = i?.data ?: return
        if (u.scheme != JOIN_SCHEME) return
        when (u.host) { "joined" -> SyncJoin.cameBack(this, u); "setup" -> openAt.value = Section.Setup }
    }

    override fun onStart() { super.onStart(); front.came(this); app.store.start(); SyncMonitor.start(); app.shown() }
    override fun onResume() { super.onResume(); SyncJoin.resumed() }
    override fun onStop() {
        if (front.went(this)) {   // (not a window whose place another one took: Front)
            app.store.stop(); SyncMonitor.stop()
            if (!isChangingConfigurations) app.left()   // (a change of appearance makes the window anew: it is not left)
        }
        super.onStop()
    }
    // while files arrive or go the screen does not go dark by itself: the lock would stop them
    private var lighting: Job? = null
    private fun lit(on: Boolean) { val f = android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON; if (on) window.addFlags(f) else window.clearFlags(f) }

    override fun onDestroy() { lighting?.cancel(); page.drop(); super.onDestroy() }

    companion object { private val front = Front(); val shown: Boolean get() = front.there }
}

@Composable
fun AppRoot(store: RackStore, page: PageHost, moment: LaunchMoment, scope: CoroutineScope, openAt: MutableState<Section?>, rode: () -> Unit, start: Section = Section.Rack, setAppearance: (Appearance) -> Unit) {
    val ctx = androidx.compose.ui.platform.LocalContext.current
    var section by rememberSaveable { mutableStateOf(start) }
    // open or folded as the player left it, on its side and upright each: upright it starts folded, for the Rack's room (as the list of chains does)
    val conf = androidx.compose.ui.platform.LocalConfiguration.current
    val railKey = if (conf.screenHeightDp < 480) "sections.open.phone" else if (conf.screenWidthDp < 900) "sections.open.upright" else "sections.open"
    var railOpen by remember(railKey) { mutableStateOf(ctx.prefs().getBoolean(railKey, conf.screenWidthDp >= 900 && conf.screenHeightDp >= 480)) }
    var launch by remember { mutableStateOf(moment) }
    val appearance = remember { Appearance.of(ctx) }
    LaunchedEffect(openAt.value) { openAt.value?.let { section = it; openAt.value = null } }
    BackHandler(section != Section.Rack) { section = Section.Rack }
    // (moved, not made anew, when the device is turned: the view, the chain and the sheet that were open stay)
    val body = remember(store, page) { movableContentOf { m: Modifier ->
        if (section == Section.Rack) RackScreen(store, { section = Section.Setup }, m) else PageTab(page, section, m)
    } }
    Box(Modifier.fillMaxSize()) {
        BoxWithConstraints(if (launch != LaunchMoment.Ordinary) Modifier.clearAndSetSemantics { } else Modifier) {
            if (maxWidth < 600.dp) Column {
                body(Modifier.weight(1f).windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Top)).consumeWindowInsets(WindowInsets.navigationBars))
                // (by its height: isImeVisible begins with yes and, in a window made anew for another appearance, stayed so, with no
                // keyboard there and the bar gone: 2026-12-22)
                if (WindowInsets.ime.getBottom(androidx.compose.ui.platform.LocalDensity.current) == 0) SectionBar(section, appearance, setAppearance) { section = it }
            } else Row {
                SectionRail(section, railOpen, { railOpen = it; ctx.prefs().edit().putBoolean(railKey, it).apply() }, store, appearance, setAppearance) { section = it }
                body(Modifier.weight(1f).windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.End + WindowInsetsSides.Vertical)))
            }
        }
        if (launch != LaunchMoment.Ordinary) LaunchRide(launch, store) { launch = LaunchMoment.Ordinary; rode() }
    }
    store.large?.let { d -> LargePanel(store, d) { store.large = null } }
    SyncSheets(scope)
}
