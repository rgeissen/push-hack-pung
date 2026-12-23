package live.pung.android

import android.app.Application
import android.graphics.Bitmap
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import live.pung.android.rack.*
import org.junit.*
import org.junit.Assert.*
import org.junit.runner.RunWith
import org.junit.runners.MethodSorters
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import java.io.File

private const val PAD = "w1210dp-h834dp-land-notnight-xhdpi"
private const val PAD_UP = "w834dp-h1210dp-port-notnight-xhdpi"
private const val PHONE = "w412dp-h915dp-port-notnight-xhdpi"
private const val PHONE_SIDE = "w915dp-h412dp-land-notnight-xhdpi"

/**
 * The app's own screens, on Pung's own answers: pressed as a player presses them (a_...), and drawn at an iPad's sizes and
 * a phone's (b_..., into build/android/shots). Needs the door: bash android/standin.sh door.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], application = Application::class, qualifiers = PAD)
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class ScreensTest {
    @get:Rule val ui = createAndroidComposeRule<androidx.activity.ComponentActivity>()
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private lateinit var store: RackStore
    private lateinit var page: PageHost

    @Before fun open() {
        Pung.door = Door()
        store = RackStore(scope = scope); SyncMonitor.scope = scope
        ui.mainClock.autoAdvance = false   // (the levels never rest: the clock is moved by hand)
    }
    @After fun close() { store.stop(); scope.cancel() }

    private fun show(section: Section = Section.Rack, moment: LaunchMoment = LaunchMoment.Ordinary) {
        page = PageHost(ui.activity, { _, _ -> false }, {}) {}
        ui.setContent { CompositionLocalProvider(LocalInspectionMode provides true) { PungTheme { AppRoot(store, page, moment, scope, mutableStateOf(null), {}, section) {} } } }
        store.start()
        until("the Rack and its instruments") { store.ready && store.modules.isNotEmpty() }
        settle()
    }
    private fun until(what: String, ok: () -> Boolean) {
        val end = System.currentTimeMillis() + 15_000
        while (!ok()) { if (System.currentTimeMillis() > end) fail("not within 15 s: $what (problem: ${store.problem}, saved: ${store.saved})"); looper(); ui.mainClock.advanceTimeByFrame(); Thread.sleep(15) }
    }
    /** the main thread's own clock stands still in Robolectric: what waits on it (the store's look at the levels) needs it moved */
    private fun looper() = org.robolectric.shadows.ShadowLooper.idleMainLooper(20, java.util.concurrent.TimeUnit.MILLISECONDS)
    private fun settle(ms: Long = 700) { val end = System.currentTimeMillis() + ms; while (System.currentTimeMillis() < end) { looper(); ui.mainClock.advanceTimeBy(48); Thread.sleep(20) } }
    private fun press(words: String, sub: Boolean = false, which: Int = 0) { ui.onAllNodes(hasContentDescription(words, sub) or hasText(words, sub))[which].performTouchInput { click() }; settle(350) }
    private fun shot(name: String) {
        settle(900)
        val dir = File(System.getProperty("pung.shots")!!).apply { mkdirs() }
        // (a sheet or a menu is a window of its own: the last one is in front). Each window is drawn into a picture as it stands
        ui.onAllNodes(isRoot()).fetchSemanticsNodes().map { (it.root as androidx.compose.ui.platform.ViewRootForTest).view.rootView }.distinct().forEachIndexed { i, v ->
            val b = Bitmap.createBitmap(v.width, v.height, Bitmap.Config.ARGB_8888)
            v.draw(android.graphics.Canvas(b))
            File(dir, if (i == 0) "$name.png" else "$name.$i.png").outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 100, it) }
        }
    }

    companion object {
        /** the rack the pictures show: as the iPad's own screens have it, five chains with all three kinds */
        fun fill() {
            Door.clear()
            Door.chain("Bass", "moog" to "instrument", set = mapOf("channel" to 0, "key_hi" to 47))
            Door.chain("Keys", "arp" to "midi_fx", "braids" to "instrument", "freeverb" to "audio_fx", set = mapOf("key_lo" to 48, "gain_db" to -4.5))
            Door.chain("Drums", "krautdrums" to "instrument", set = mapOf("channel" to 9))
            Door.chain("Pad", "plaits" to "instrument", set = mapOf("solo" to false, "mute" to true))
        }
    }

    // ---- pressed ----

    @Test fun a1_anEmptyRackTakesItsFirstSoundWithOnePress() {
        Door.clear(); show()
        ui.onNodeWithText("Pick a Sound. Play.").assertExists()
        shot("empty")
        press("Choose Braids", sub = true)
        until("Braids in a chain") { store.chains.any { it.instrument?.module == "braids" } }
        until("its device") { store.chains.first().instrument!!.n >= 0 }
    }

    @Test fun a2_muteAndSoloReachPung() {
        fill(); show()
        // (a unit is one element for TalkBack, its switches are actions of it: a finger presses them where they are)
        fun unit(name: String, x: Float) { ui.onNode(hasContentDescription("$name, ", substring = true)).performTouchInput { click(percentOffset(x, 0.5f)) }; settle(350) }
        unit("Bass", 0.872f)
        until("muted in Pung") { Door.chains().first { it.getString("name") == "Bass" }.getBoolean("mute") }
        unit("Keys", 0.923f)
        until("solo in Pung") { Door.chains().first { it.getString("name") == "Keys" }.getBoolean("solo") }
    }

    @Test fun a3_theKeyboardPlaysAndNoKeyHangs() {
        fill(); show()
        store.selection = store.chains.first { it.name == "Pad" }.id; settle()
        val k = ui.onAllNodes(hasContentDescription("Keyboard"))[0]
        k.performTouchInput { down(0, percentOffset(0.05f, 0.9f)); down(1, percentOffset(0.4f, 0.9f)) }
        until("two keys held") { store.heldKeys.values.any { it.size == 2 } }
        k.performTouchInput { moveTo(0, percentOffset(0.12f, 0.9f)) }   // (a finger slides on)
        until("the first key let go, the next held") { store.heldKeys.values.any { 62 in it && 60 !in it } || store.heldKeys.values.any { it.size == 2 } }
        k.performTouchInput { up(0); up(1) }
        until("none held") { store.heldKeys.values.all { it.isEmpty() } }
    }

    @Test fun a4_aNewChainThroughTheSheet() {
        fill(); show()
        val n = store.chains.size
        press("New chain")
        ui.onNode(hasSetTextAction()).performTextInput("gillet"); settle()
        shot("add-sheet")
        ui.onAllNodesWithText("Braids", substring = true).onLast().performTouchInput { click() }
        until("one chain more") { store.chains.size == n + 1 }
        until("into it") { ui.onAllNodes(hasContentDescription("Channel & keys")).fetchSemanticsNodes().isNotEmpty() }
    }

    @Test fun a5_aZoneIsSetByPlaying() {
        fill(); show()
        store.selection = store.chains.first { it.name == "Pad" }.id
        press("Keys", which = 0); settle()
        press("Set the keys of Pad by playing")
        val k = ui.onAllNodes(hasContentDescription("Keyboard"))[0]
        k.performTouchInput { click(percentOffset(0.3f, 0.95f)) }; settle()
        k.performTouchInput { click(percentOffset(0.6f, 0.95f)) }
        until("the zone in Pung") { Door.chains().first { it.getString("name") == "Pad" }.let { it.getInt("key_lo") > 21 && it.getInt("key_hi") < 108 && it.getInt("key_lo") < it.getInt("key_hi") } }
    }

    /** a sound changed and kept with one press, named by Pung, renamed after; then changed again: saved over, taken back, both kept */
    private fun aSoundIsSaved(name: String) {
        Door.clear(); Door.chain("Keys", "braids" to "instrument"); Door.ask("POST", "/api/rack/on", "on" to true); show()
        val c = store.chains.first(); store.selection = c.id; press("Chain", which = 0)
        until("its device") { store.chains.first().instrument!!.n >= 0 }
        val n = store.chains.first().instrument!!.n
        fun sounds() = Door.ask("GET", "/api/devices/$n/sounds").getJSONObject("sounds")
        fun mine() = sounds().getJSONArray("user").each { it.getString("name") }
        mine().forEach { Door.ask("POST", "/api/devices/$n/sounds/delete", "name" to it) }
        fun turn(v: String) { Door.ask("POST", "/api/devices/$n/param", "key" to "synth:timbre", "value" to v); settle(300) }
        turn("0.61")
        if (ui.onAllNodesWithText("Save sound").fetchSemanticsNodes().isEmpty()) press("Keys, ", sub = true)   // (a phone's list leads into the chain)
        press("Save sound")
        until("kept") { mine().size == 1 && store.saved?.how == "new" }
        shot("saved-$name")
        press("Rename"); shot("saved-name-$name")
        ui.onNode(hasSetTextAction()).performTextReplacement("Glass Bee"); settle()
        ui.onAllNodesWithText("Rename").onLast().performTouchInput { click() }
        until("renamed") { store.saved?.how == "named" && mine() == listOf("Glass Bee") }
        press("Save sound"); until("nothing changed") { store.saved?.how == "same" }
        turn("0.32"); press("Save sound"); until("saved over") { store.saved?.how == "over" }
        assert(mine() == listOf("Glass Bee"))
        press("Undo"); until("taken back") { store.saved?.how == "undone" }
        press("Save sound"); until("over again") { store.saved?.how == "over" }
        shot("saved-over-$name"); press("Keep both"); until("both") { mine().size == 2 }
        assert(mine().toSet() == setOf("Glass Bee", "Glass Bee 2")) { "${mine()}" }
        press("Both are kept", sub = true); assert(store.saved == null) { "a press on the words leaves them standing" }
        mine().forEach { Door.ask("POST", "/api/devices/$n/sounds/delete", "name" to it) }
    }
    @Test fun a6_aSoundIsSavedInOnePress() = aSoundIsSaved("pad")
    @Test @Config(qualifiers = PHONE) fun a7_aSoundIsSavedOnAPhone() = aSoundIsSaved("phone")

    // ---- drawn ----

    private fun rack(name: String) { fill(); show(); shot("rack-$name") }
    @Test fun b01_rack() = rack("pad")
    @Test @Config(qualifiers = "w1210dp-h834dp-land-night-xhdpi") fun b02_rackDark() = rack("pad-dark")
    @Test @Config(qualifiers = PAD_UP) fun b03_rackUpright() = rack("pad-up")
    @Test @Config(qualifiers = PHONE) fun b04_rackPhone() = rack("phone")
    @Test @Config(qualifiers = PHONE_SIDE) fun b05_rackPhoneSide() = rack("phone-side")

    private fun keys(name: String) { fill(); show(); store.selection = store.chains[1].id; press("Keys", which = 0); shot("keys-$name") }
    @Test fun b06_keys() = keys("pad")
    @Test @Config(qualifiers = PHONE) fun b07_keysPhone() = keys("phone")

    private fun chain(name: String) { fill(); show(); store.selection = store.chains[1].id; press("Chain", which = 0); shot("chain-$name") }
    @Test fun b08_chain() = chain("pad")
    @Test @Config(qualifiers = "w834dp-h1210dp-port-night-xhdpi") fun b09_chainUpright() = chain("pad-up-dark")
    @Test @Config(qualifiers = PHONE) fun b10_chainPhone() { chain("phone-list"); ui.onAllNodes(hasContentDescription("Keys", substring = true) and hasClickAction()).onLast(); store.wanted = null }

    @Test fun b11_settings() { fill(); show(); store.selection = store.chains[1].id; press("Chain", which = 0); press("Channel & keys"); shot("settings") }
    @Test fun b12_save() { fill(); show(); press("Save the rack"); shot("save") }
    @Test fun b13_ride() { fill(); show(moment = LaunchMoment.Update); settle(3000); shot("ride") }
    @Test fun b14_logo() {
        ui.setContent { PungTheme { androidx.compose.foundation.layout.Column { for (t in listOf(0.2, 1.0, 2.0, 99.0)) PungRideLogo(androidx.compose.ui.Modifier.weight(1f)) { t } } } }
        shot("logo")
    }
}
