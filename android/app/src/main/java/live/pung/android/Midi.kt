// Every MIDI keyboard the device has (USB, Bluetooth once paired, another app's output) into the Rack, and a MIDI input
// of Pung's own that other apps (a sequencer) send to: PungMidiService. Android's apps share no plugin standard; this is
// how the Rack is played by another app.
package live.pung.android

import android.content.Context
import android.media.midi.MidiDevice
import android.media.midi.MidiDeviceInfo
import android.media.midi.MidiDeviceService
import android.media.midi.MidiDeviceStatus
import android.media.midi.MidiManager
import android.media.midi.MidiReceiver
import android.os.Handler
import android.os.HandlerThread

/** what arrives, straight into the Rack */
private class IntoRack : MidiReceiver() {
    override fun onSend(msg: ByteArray, offset: Int, count: Int, timestamp: Long) = Pung.door.midi(msg, offset, count)
}

class Midi(private val app: Context) {
    private val manager = app.getSystemService(Context.MIDI_SERVICE) as MidiManager?
    private val thread = HandlerThread("pung-midi").apply { start() }
    private val hand = Handler(thread.looper)
    private val open = mutableMapOf<Int, MidiDevice>()   // (touched on the MIDI thread alone)

    private val seen = object : MidiManager.DeviceCallback() {
        override fun onDeviceAdded(d: MidiDeviceInfo) = connect(d)
        override fun onDeviceRemoved(d: MidiDeviceInfo) { open.remove(d.id)?.close() }
    }

    @Suppress("DEPRECATION")   // (the transport's own calls are Android 13's; these answer on every Android the app runs on)
    fun start() {
        val m = manager ?: return
        m.registerDeviceCallback(seen, hand)
        hand.post { m.devices.forEach(::connect) }
    }

    fun stop() {
        manager?.unregisterDeviceCallback(seen)
        hand.post { open.values.forEach { runCatching { it.close() } }; open.clear(); thread.quitSafely() }
    }

    private fun connect(d: MidiDeviceInfo) {
        // (what a device sends is its output port; Pung's own service is not listened to)
        if (d.outputPortCount == 0 || open.containsKey(d.id)) return
        if (d.properties.getParcelable<android.content.pm.ServiceInfo>("service_info")?.packageName == app.packageName) return
        manager?.openDevice(d, { dev ->
            if (dev == null) return@openDevice
            if (open.containsKey(d.id)) { dev.close(); return@openDevice }
            open[d.id] = dev
            for (p in 0 until d.outputPortCount) dev.openOutputPort(p)?.connect(IntoRack())
        }, hand)
    }
}

/** "Pung Rack" among another app's MIDI outputs */
class PungMidiService : MidiDeviceService() {
    override fun onGetInputPortReceivers(): Array<MidiReceiver> = arrayOf(IntoRack())
    // (another app plays the Rack: it sounds from then on, whether its window was opened or not)
    override fun onDeviceStatusChanged(s: MidiDeviceStatus) {
        playing = s.isInputPortOpen(0); val app = application as? PungApp
        if (playing) app?.play() else if (!MainActivity.shown) app?.left()   // (it let go, and nobody looks)
    }
    companion object { @Volatile var playing = false; private set }
}
