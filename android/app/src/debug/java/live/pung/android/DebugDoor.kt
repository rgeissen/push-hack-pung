package live.pung.android

import android.app.Activity
import android.app.Application
import android.content.ContentProvider
import android.content.ContentValues
import android.net.LocalServerSocket
import android.net.LocalSocket
import android.net.Uri
import android.os.Bundle
import android.os.Process
import android.view.WindowManager
import java.io.ByteArrayOutputStream
import kotlin.concurrent.thread

/**
 * The debug build's door for tests (android/device-check.py): Pung in the running app, asked over the USB cable
 * (adb forward tcp:7871 localabstract:pung-debug) as the app's own screens ask it. It answers the debugging bridge (the
 * shell's user) and nobody else, and is no part of a release build. A provider, because Android makes it as the app starts.
 */
class DebugDoor : ContentProvider() {
    override fun onCreate(): Boolean {
        // (a device under test stays awake while Pung is in front: a locked one shows nothing to look at)
        (context?.applicationContext as? Application)?.registerActivityLifecycleCallbacks(object : Application.ActivityLifecycleCallbacks {
            override fun onActivityCreated(a: Activity, b: Bundle?) { a.window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON) }
            override fun onActivityStarted(a: Activity) {}
            override fun onActivityResumed(a: Activity) {}
            override fun onActivityPaused(a: Activity) {}
            override fun onActivityStopped(a: Activity) {}
            override fun onActivitySaveInstanceState(a: Activity, b: Bundle) {}
            override fun onActivityDestroyed(a: Activity) {}
        })
        thread(isDaemon = true, name = "debug-door") {
            val s = LocalServerSocket("pung-debug")
            while (true) { val c = s.accept(); if (c.peerCredentials.uid in setOf(Process.SHELL_UID, 0)) thread(isDaemon = true) { runCatching { serve(c) }; c.close() } else c.close() }
        }
        return true
    }

    private fun serve(c: LocalSocket) {
        val i = c.inputStream.buffered()
        val head = ByteArrayOutputStream()
        while (!head.toString("ISO-8859-1").endsWith("\r\n\r\n")) { val b = i.read(); if (b < 0) return; head.write(b) }
        val lines = head.toString("ISO-8859-1").split("\r\n")
        val (method, target) = lines[0].split(" ")
        val n = lines.firstOrNull { it.startsWith("Content-Length:", true) }?.substringAfter(":")?.trim()?.toInt() ?: 0
        val body = ByteArray(n)
        var have = 0
        while (have < n) { val k = i.read(body, have, n - have); if (k < 0) return; have += k }
        val a = Pung.door.open(method, target, if (n > 0) body else null)
        val o = c.outputStream
        o.write("HTTP/1.1 ${a?.code ?: 503} Pung\r\nContent-Type: ${a?.type ?: "text/plain"}\r\nConnection: close\r\n\r\n".toByteArray())
        if (a == null) return
        try { val buf = ByteArray(16384); while (true) { val k = a.read(buf, 0, buf.size); if (k < 0) break; o.write(buf, 0, k); o.flush() } } finally { a.end() }
    }

    override fun query(u: Uri, p: Array<String>?, s: String?, a: Array<String>?, o: String?) = null
    override fun getType(u: Uri): String? = null
    override fun insert(u: Uri, v: ContentValues?): Uri? = null
    override fun delete(u: Uri, s: String?, a: Array<String>?) = 0
    override fun update(u: Uri, v: ContentValues?, s: String?, a: Array<String>?) = 0
}
