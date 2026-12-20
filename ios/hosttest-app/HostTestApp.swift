// A host of our own for the Pung Rack (docs/PUNG-IOS.md, "The design", 1), for the simulator where AUM and GarageBand
// are not. It loads the Rack as a host loads an AUv3 instrument (out of process), three times, and holds what a host's
// project needs of a plugin:
//   * each instance is a rack of its own: A is given Braids through its state (fullState, as a project gives it back),
//     B is left empty; a chord to both is heard from A and not from B;
//   * the state is the project's: A's state, read back, names Braids, and given to a new instance C it sounds there too
//     (a project saved and opened again);
//   * a note sounds where the host put it: scheduled 300 frames into a block, it starts 300 frames after one at the
//     block's start, or up to one of the instrument's own blocks later (128 of its frames at 44.1 kHz: an instrument
//     takes its notes at the start of its block, src/bridge.c), and never earlier.
// Each instance renders offline at 48 kHz in an engine of its own. xcrun simctl launch --console; it ends 0 when all held.
import AVFoundation
import SwiftUI

@main
struct HostTestApp: App {
    init() { Task.detached { await HostTest.run() } }
    var body: some Scene { WindowGroup { Text("Pung Rack host test") } }
}

final class Instance {
    let name: String
    let unit: AVAudioUnit
    let engine = AVAudioEngine()
    let buf: AVAudioPCMBuffer

    init(_ name: String, _ unit: AVAudioUnit) throws {
        self.name = name
        self.unit = unit
        let fmt = AVAudioFormat(standardFormatWithSampleRate: 48000, channels: 2)!
        engine.attach(unit)
        engine.connect(unit, to: engine.mainMixerNode, format: fmt)
        try engine.enableManualRenderingMode(.offline, format: fmt, maximumFrameCount: 512)
        try engine.start()
        buf = AVAudioPCMBuffer(pcmFormat: engine.manualRenderingFormat, frameCapacity: 512)!
    }

    /// one block of 512 with a note scheduled at offset (AUEventSampleTimeImmediate + offset): the first sounding sample
    func onset(at offset: Int64) -> Int {
        let midi = unit.auAudioUnit.scheduleMIDIEventBlock!
        var m: [UInt8] = [0x90, 60, 120]
        midi(AUEventSampleTimeImmediate + offset, 0, 3, &m)
        guard (try? engine.renderOffline(512, to: buf)) == .success else { return -1 }
        var m2: [UInt8] = [0x80, 60, 0]
        midi(AUEventSampleTimeImmediate, 0, 3, &m2)
        let p = buf.floatChannelData![0]
        let first = (0..<Int(buf.frameLength)).first { abs(p[$0]) > 1e-4 } ?? -1
        _ = render(48000)   // (the note dies away)
        return first
    }

    /// renders frames and says the loudest sample
    func render(_ frames: Int) -> Float {
        var peak: Float = 0, done = 0
        while done < frames {
            let n = AVAudioFrameCount(min(512, frames - done))
            guard (try? engine.renderOffline(n, to: buf)) == .success else { return -1 }
            for ch in 0..<Int(buf.format.channelCount) {
                let p = buf.floatChannelData![ch]
                for i in 0..<Int(buf.frameLength) { peak = max(peak, abs(p[i])) }
            }
            done += Int(n)
        }
        return peak
    }

    func notes(on: Bool) {
        let midi = unit.auAudioUnit.scheduleMIDIEventBlock!
        for n: UInt8 in [48, 55, 60, 64] { var m: [UInt8] = [on ? 0x90 : 0x80, n, on ? 110 : 0]; midi(AUEventSampleTimeImmediate, 0, 3, &m) }
    }

    /// the rack's stack as the host's project keeps it, once the instance has its rack
    var rack: [String: Any]? {
        guard let d = unit.auAudioUnit.fullState?["pungRack"] as? Data else { return nil }
        return (try? JSONSerialization.jsonObject(with: d)) as? [String: Any]
    }
}

enum HostTest {
    static func say(_ s: String) { print("hosttest-app: " + s); fflush(stdout) }
    static func fail(_ s: String) -> Never { say("FAIL: " + s); exit(1) }
    static let desc = AudioComponentDescription(componentType: kAudioUnitType_MusicDevice, componentSubType: fourCC("PgRk"),
                                                componentManufacturer: fourCC("Pung"), componentFlags: 0, componentFlagsMask: 0)

    static func open(_ name: String) async -> Instance {
        do { return try Instance(name, try await AVAudioUnit.instantiate(with: desc, options: .loadOutOfProcess)) }
        catch { fail("\(name) did not load: \(error)") }
    }

    /// renders (as a host does, at about real time) until the condition holds; false after the time is up
    static func until(_ i: Instance, seconds: Double, _ ok: () -> Bool) async -> Bool {
        let end = Date().addingTimeInterval(seconds)
        while Date() < end {
            if ok() { return true }
            _ = i.render(4800)
            try? await Task.sleep(nanoseconds: 100_000_000)
        }
        return ok()
    }

    static func chord(_ i: Instance) -> Float {
        _ = i.render(48000)   // (it settles)
        i.notes(on: true)
        let peak = i.render(48000 * 2)
        i.notes(on: false)
        _ = i.render(4800)
        return peak
    }

    static func names(_ rack: [String: Any]?, _ module: String) -> Bool {
        ((rack?["modules"] as? [[String: Any]]) ?? []).contains { $0["module"] as? String == module }
    }

    static func run() async {
        say("components found: \(AVAudioUnitComponentManager.shared().components(matching: desc).map { $0.name })")
        let a = await open("A"), b = await open("B")
        // A's rack is there once Pung in the extension is up (its state names it then)
        guard await until(a, seconds: 180, { a.rack != nil }), var st = a.rack else { fail("A never had a rack") }
        say("A has its rack: \((st["rack"] as? [String: Any])?["chains"].map { "\(($0 as? [Any])?.count ?? 0) chain(s)" } ?? "?")")
        // Braids on A's first chain, given as a project gives a plugin its state back
        var mods = (st["modules"] as? [[String: Any]]) ?? []
        mods.append(["device": "instrument", "module": "braids", "portable": true,
                     "rack": ["chain": 0, "index": 0, "kind": "instrument"], "patch": NSNull()])
        st["modules"] = mods
        var full = a.unit.auAudioUnit.fullState ?? [:]
        full["pungRack"] = try! JSONSerialization.data(withJSONObject: st)
        a.unit.auAudioUnit.fullState = full
        guard await until(a, seconds: 120, { names(a.rack, "braids") }) else { fail("A's state never named Braids") }
        _ = await until(b, seconds: 3) { false }   // (B renders too while Braids is made in A)
        let pa = chord(a), pb = chord(b)
        say(String(format: "A (Braids) heard peak %.3f; B (empty) heard peak %.4f", pa, pb))
        if pa <= 0.01 { fail("A was silent") }
        if pb > 0.001 { fail("B sounded: the instances are not racks of their own") }
        if names(b.rack, "braids") { fail("B's state names Braids") }
        // a note at its own sample
        _ = a.render(48000)
        let early = a.onset(at: 0), late = a.onset(at: 300)
        say("a note at the block's start sounds from sample \(early); one scheduled 300 in, from sample \(late)")
        let grid = Int((128.0 * 48000 / 44100).rounded(.up)) + 2   // (one instrument block, in the host's frames)
        if early < 0 || late < 0 || late - early < 300 - 2 || late - early > 300 + grid {
            fail("the note did not land where the host put it (\(late - early) frames after the first, 300 meant)")
        }
        // the project saved and opened again: A's state, read back, into a new instance
        guard let saved = a.unit.auAudioUnit.fullState else { fail("A gave no state") }
        let c = await open("C")
        c.unit.auAudioUnit.fullState = saved
        guard await until(c, seconds: 120, { names(c.rack, "braids") }) else { fail("C never took A's state") }
        _ = await until(c, seconds: 3) { false }
        let pc = chord(c)
        say(String(format: "C (A's state) heard peak %.3f", pc))
        if pc <= 0.01 { fail("C was silent") }
        say("HELD: three instances, three racks, the state round trip")
        exit(0)
    }

    static func fourCC(_ s: String) -> FourCharCode { s.utf8.reduce(0) { ($0 << 8) | FourCharCode($1) } }
}
