// Pung inside the app's process (docs/PUNG-ANDROID.md): the same Pung a Push runs, a library here (libpung.so), started
// once and asked with no socket (android/jni/pungjni.c), as the iPad's PungEngine.swift and PungScheme.call do it.
package live.pung.android

import android.content.Context
import android.os.Build
import android.util.Log
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.util.zip.ZipInputStream

/** one whole answer of Pung's: its status (0 while Pung is not up) and its body */
class Reply(val code: Int, val body: ByteArray) {
    val text: String get() = body.toString(Charsets.UTF_8)
    /** its JSON object ({} where it is none) */
    val json: JSONObject by lazy { runCatching { JSONObject(text) }.getOrElse { JSONObject() } }
    val ok: Boolean get() = code == 200
}

/** an answer as it is written (an event stream never ends by itself) */
interface Answer {
    val code: Int
    val type: String
    /** the next part, waiting for it; -1 once the answer is whole */
    fun read(into: ByteArray, off: Int, len: Int): Int
    fun end()
}

/** who answers: Pung in this process; a test gives one of its own (the app's screens are drawn without a device) */
interface PungDoor {
    fun open(method: String, target: String, body: ByteArray?): Answer?
    fun midi(message: ByteArray, off: Int, len: Int) {}
}

object Pung : PungDoor {
    @Volatile var door: PungDoor = this

    /** what this Pung is: "0.19.0 (15)" */
    var version = ""; private set
    var build = ""; private set
    /** how many instruments the app carries (every kind) */
    var instruments = 0; private set
    lateinit var files: File; private set
    val data: File get() = File(files, "Pung")

    @Volatile private var started = false
    /** why Pung could not be started (said on the Rack's waiting screen) */
    @Volatile var failed: String? = null; private set

    /**
     * starts Pung once. Off the main thread: the first start of a new build unpacks what the app carries.
     * [env]: words of a test's (PUNG_ACCOUNT_URL, ...).
     */
    @Synchronized fun start(app: Context, offline: Boolean = false, env: Map<String, String> = emptyMap()) {
        if (started) return
        started = true
        try {
            files = app.filesDir
            val info = app.packageManager.getPackageInfo(app.packageName, 0)
            version = info.versionName ?: ""; build = info.longVersionCode.toString()
            val shipped = unpack(app)
            instruments = runCatching { org.json.JSONArray(File(shipped, "instruments.json").readText()).let { a -> (0 until a.length()).count { a.getJSONObject(it).getString("id") != "midi-sink" } } }.getOrDefault(0)
            data.mkdirs()
            // (the Rack plays from the start: src/rackstack.go reads it once, where there is no rack yet)
            if (!File(data, "rack.json").exists()) File(data, "rack-on").writeText("the Pung Rack on Android plays from the start\n")
            val config = File(data, "hack.json").apply { writeText("""{"id":"pung","name":"Pung","port":7812}""") }
            val log = File(data, "pung.log")
            // (before Go's library is loaded: it copies the environment then)
            System.loadLibrary("pungpaths")
            System.loadLibrary("pung")
            System.loadLibrary("pungjni")
            logTo(log.path)
            env("PUNG_DATA", data.path)
            env("PUNG_FRAMEWORKS", app.applicationInfo.nativeLibraryDir)
            env("LD_LIBRARY_PATH", app.applicationInfo.nativeLibraryDir)  // (an emulator is a program of its own: Android looks nowhere for its libraries)
            env("PUNG_NO_SUPERVISOR", "1")
            env("PUNG_DEVICE_NAME", deviceName(app))
            env("HOME", files.path)
            env("TMPDIR", app.cacheDir.path)
            for ((k, v) in env) env(k, v)
            val args = mutableListOf("-config", config.path, "-modules", File(shipped, "modules").path, "-data", data.path,
                "-presets", "", "-socket", File(app.cacheDir, "d.sock").path, "-log", log.path)
            if (offline) args += "-offline"
            run(args.joinToString("\u001f"))
        } catch (e: Throwable) {   // (an UnsatisfiedLinkError is an Error: a processor the app is not built for)
            Log.e("pung", "Pung could not be started", e)
            failed = if (Build.SUPPORTED_64_BIT_ABIS.contains("arm64-v8a")) (e.message ?: e.javaClass.simpleName)
                     else "This device has no 64-bit Arm processor, which Pung needs."
        }
    }

    fun deviceName(app: Context): String =
        android.provider.Settings.Global.getString(app.contentResolver, android.provider.Settings.Global.DEVICE_NAME)?.takeIf { it.isNotBlank() } ?: Build.MODEL

    /** what the app carries and is no library, in a folder of its own for each build; the builds before go */
    private fun unpack(app: Context): File {
        val root = File(files, "shipped")
        // (a build installed over itself while it is made has the same number: its time tells them apart)
        val stamp = build + "-" + app.packageManager.getPackageInfo(app.packageName, 0).lastUpdateTime
        val to = File(root, stamp)
        if (!File(to, ".whole").exists()) {
            to.deleteRecursively()
            to.mkdirs()
            val base = to.canonicalPath + File.separator
            ZipInputStream(app.assets.open("shipped.zip").buffered(1 shl 16)).use { z ->
                val buf = ByteArray(1 shl 16)
                while (true) {
                    val e = z.nextEntry ?: break
                    val f = File(to, e.name)
                    check(f.canonicalPath.startsWith(base)) { "shipped.zip: ${e.name}" }
                    if (e.isDirectory) { f.mkdirs(); continue }
                    f.parentFile?.mkdirs()
                    f.outputStream().use { o -> while (true) { val n = z.read(buf); if (n < 0) break; o.write(buf, 0, n) } }
                }
            }
            File(to, ".whole").writeText(stamp)
        }
        root.listFiles()?.filter { it.name != stamp }?.forEach { it.deleteRecursively() }
        return to
    }

    // ---- asking ----

    override fun open(method: String, target: String, body: ByteArray?): Answer? {
        val id = if (failed == null && loaded) serveStart(method, target, body) else 0
        if (id == 0) return null
        val type = arrayOfNulls<String>(1)
        val code = serveHead(id, type)
        return object : Answer {
            override val code = code
            override val type = type[0] ?: ""
            override fun read(into: ByteArray, off: Int, len: Int): Int { val n = serveRead(id, into, off, len); return if (n <= 0) -1 else n }
            override fun end() = serveEnd(id)
        }
    }

    override fun midi(message: ByteArray, off: Int, len: Int) { if (loaded) midiIn(message, off, len) }

    /** one request answered whole. It blocks while Pung answers: never on the main thread. */
    fun call(method: String, path: String, body: ByteArray? = null): Reply {
        val a = door.open(method, path, body) ?: return Reply(0, ByteArray(0))
        try {
            val out = ByteArrayOutputStream()
            val buf = ByteArray(16384)
            while (true) { val n = a.read(buf, 0, buf.size); if (n < 0) break; out.write(buf, 0, n) }
            return Reply(a.code, out.toByteArray())
        } finally { a.end() }
    }

    private val loaded: Boolean get() = started && failed == null && up
    @Volatile private var up = false
    private fun run(args: String) { runArgs(args); up = true }

    fun soundOn(): Boolean = loaded && audioStart()
    fun soundOff() { if (loaded) audioStop() }
    /** rate, burst, frames between Pung and the output, dropouts */
    fun sound(): IntArray = if (loaded) audioFacts() else IntArray(4)
    fun saysNetwork(doc: String) { if (loaded) network(doc) }

    private external fun env(key: String, value: String)
    private external fun logTo(path: String)
    private external fun runArgs(args: String)
    private external fun network(doc: String)
    private external fun serveStart(method: String, target: String, body: ByteArray?): Int
    private external fun serveHead(id: Int, type: Array<String?>): Int
    private external fun serveRead(id: Int, into: ByteArray, off: Int, len: Int): Int
    private external fun serveEnd(id: Int)
    private external fun midiIn(message: ByteArray, off: Int, len: Int)
    private external fun audioStart(): Boolean
    private external fun audioStop()
    private external fun audioFacts(): IntArray
}
