// A host of our own for the Pung Rack (docs/PUNG-IOS.md, "The design", 1), for the simulator where AUM and GarageBand
// are not. It loads the Rack as a host loads an AUv3 instrument (out of process), three times, and holds what a host's
// project needs of a plugin:
//   * each instance is a rack of its own: A is given Braids through its state (fullState, as a project gives it back),
//     B is left empty; a chord to both is heard from A and not from B;
//   * the state is the project's: A's state, read back, names Braids, and given to a new instance C it sounds there too
//     (a project saved and opened again);
//   * a note sounds where the host put it: scheduled 300 frames into a block, it starts 300 frames after one at the
//     block's start, give or take one of the instrument's own blocks (128 of its frames at 44.1 kHz: an instrument
//     takes its notes at the start of its next block, src/bridge.c, so each note is up to that late, each by its own
//     amount); before, every note of a block sounded at its start;
//   * what the host can automate: 177 parameters at their addresses, the first chain's named after Braids' controls once
//     it is there; the chain's volume set by the host's knob, and by automation scheduled with a block, silences it;
//     a change made in the rack (its state) reaches the host's parameter;
//   * presets: a rack kept in the player's library ("Host Test Rack", put there by the Mac's side of the test) is one of
//     the plugin's presets, and choosing it in B plays Braids there; B's state kept as a user preset of the host's, B
//     emptied, and the user preset chosen: Braids again;
//   * the host's transport is the instruments': TinySID (which plays its tune only while a transport runs) is silent in
//     D while this host says it is stopped, and plays once it says it moves, at its tempo.
// Each instance renders offline at 48 kHz in an engine of its own. xcrun simctl launch --console; it ends 0 when all held.
import AVFoundation
import CoreAudioKit
import SwiftUI
import UIKit

@main
struct HostTestApp: App {
    init() {
        // -hold: one Pung Rack with Braids, held open and playing as a music app holds it, until this host is ended (the
        // app's Live is tested against it: ios/rack-uitests, testLiveShowsTheRacksOpenInHosts)
        if ProcessInfo.processInfo.arguments.contains("-hold") { Task.detached { await HostTest.hold() }; return }
        Task.detached { await HostTest.run() }
    }
    // -window W H (with -hold): the held Rack's own window as a host shows it, at that size (ios/rack-uitests,
    // testTheKeysInAHost)
    var body: some Scene {
        WindowGroup {
            let a = ProcessInfo.processInfo.arguments
            if let i = a.firstIndex(of: "-window"), i + 2 < a.count, let w = Double(a[i + 1]), let h = Double(a[i + 2]) {
                VStack { HeldWindow().frame(width: w, height: h).border(.gray); Spacer() }
            } else { Text("Pung Rack host test") }
        }
    }
}

struct HeldWindow: UIViewControllerRepresentable {
    func makeUIViewController(context: Context) -> UIViewController {
        let box = UIViewController()
        Task { @MainActor in
            while HostTest.held == nil { try? await Task.sleep(nanoseconds: 200_000_000) }
            guard let vc = await HostTest.held?.0.auAudioUnit.requestViewController() else { return }
            box.addChild(vc); vc.view.frame = box.view.bounds; vc.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            box.view.addSubview(vc.view); vc.didMove(toParent: box)
        }
        return box
    }
    func updateUIViewController(_ v: UIViewController, context: Context) {}
}

final class Instance {
    let name: String
    let unit: AVAudioUnit
    let engine = AVAudioEngine()
    let buf: AVAudioPCMBuffer

    init(_ name: String, _ unit: AVAudioUnit, clock: HostClock? = nil) throws {
        self.name = name
        self.unit = unit
        if let clock {   // (told before the render resources are made, as a host does)
            unit.auAudioUnit.musicalContextBlock = { tempo, num, den, beat, downbeat, sample in
                tempo?.pointee = clock.bpm
                beat?.pointee = clock.beat
                return true
            }
            unit.auAudioUnit.transportStateBlock = { flags, sample, start, end in
                flags?.pointee = clock.playing ? [.changed, .moving] : [.changed]
                return true
            }
        }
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

    func notes(on: Bool, channel: UInt8 = 0) {
        let midi = unit.auAudioUnit.scheduleMIDIEventBlock!
        for n: UInt8 in [48, 55, 60, 64] { var m: [UInt8] = [(on ? 0x90 : 0x80) | channel, n, on ? 110 : 0]; midi(AUEventSampleTimeImmediate, 0, 3, &m) }
    }

    /// the rack's stack as the host's project keeps it, once the instance has its rack
    var rack: [String: Any]? {
        guard let d = unit.auAudioUnit.fullState?["pungRack"] as? Data else { return nil }
        return (try? JSONSerialization.jsonObject(with: d)) as? [String: Any]
    }
}

/// a host's clock the test moves itself: its beat follows the frames rendered while it plays
final class HostClock {
    var bpm = 120.0, beat = 0.0, playing = false
}

enum HostTest {
    static func say(_ s: String) { print("hosttest-app: " + s); fflush(stdout) }
    static func fail(_ s: String) -> Never { say("FAIL: " + s); exit(1) }
    static let desc = AudioComponentDescription(componentType: kAudioUnitType_MusicDevice, componentSubType: fourCC("PgRk"),
                                                componentManufacturer: fourCC("Pung"), componentFlags: 0, componentFlagsMask: 0)

    static func open(_ name: String, clock: HostClock? = nil) async -> Instance {
        do { return try Instance(name, try await AVAudioUnit.instantiate(with: desc, options: .loadOutOfProcess), clock: clock) }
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

    static func chord(_ i: Instance, channel: UInt8 = 0) -> Float {
        _ = i.render(48000)   // (it settles)
        i.notes(on: true, channel: channel)
        let peak = i.render(48000 * 2)
        i.notes(on: false, channel: channel)
        _ = i.render(4800)
        return peak
    }

    static func names(_ rack: [String: Any]?, _ module: String) -> Bool {
        ((rack?["modules"] as? [[String: Any]]) ?? []).contains { $0["module"] as? String == module }
    }

    nonisolated(unsafe) static var held: (AVAudioUnit, AVAudioEngine)?

    static func hold() async {
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playback, options: [.mixWithOthers])
        try? session.setActive(true)
        let unit: AVAudioUnit
        do { unit = try await AVAudioUnit.instantiate(with: desc, options: .loadOutOfProcess) } catch { fail("the Rack did not load: \(error)") }
        let engine = AVAudioEngine()
        engine.attach(unit)
        engine.connect(unit, to: engine.mainMixerNode, format: nil)
        engine.mainMixerNode.outputVolume = 0   // (it plays, silently: a test makes no sound)
        do { try engine.start() } catch { fail("the host's engine did not start: \(error)") }
        held = (unit, engine)
        var st: [String: Any]?
        for _ in 0..<1800 {   // (three minutes for Pung in the extension)
            if let d = unit.auAudioUnit.fullState?["pungRack"] as? Data, let j = try? JSONSerialization.jsonObject(with: d) as? [String: Any] { st = j; break }
            try? await Task.sleep(nanoseconds: 100_000_000)
        }
        guard var s = st else { fail("the held Rack never had its rack") }
        var mods = (s["modules"] as? [[String: Any]]) ?? []
        mods.append(["device": "instrument", "module": "braids", "portable": true,
                     "rack": ["chain": 0, "index": 0, "kind": "instrument"], "patch": NSNull()])
        s["modules"] = mods
        var full = unit.auAudioUnit.fullState ?? [:]
        full["pungRack"] = try! JSONSerialization.data(withJSONObject: s)
        unit.auAudioUnit.fullState = full
        say("HOLDING a Pung Rack with Braids")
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
        if early < 0 || late < 0 || abs((late - early) - 300) > grid {
            fail("the note did not land where the host put it (\(late - early) frames after the first, 300 meant)")
        }
        // presets: a kept rack is one of the plugin's, and the host keeps its own
        let bau = b.unit.auAudioUnit
        guard await until(b, seconds: 30, { (bau.factoryPresets ?? []).contains { $0.name == "Host Test Rack" } })
        else { fail("the kept rack is not among B's presets: \((bau.factoryPresets ?? []).map { $0.name })") }
        say("B's presets: \((bau.factoryPresets ?? []).map { $0.name })")
        let emptied = bau.fullState
        bau.currentPreset = (bau.factoryPresets ?? []).first { $0.name == "Host Test Rack" }
        guard await until(b, seconds: 60, { names(b.rack, "braids") }) else { fail("the kept rack did not open in B") }
        _ = await until(b, seconds: 3) { false }
        let fromKept = chord(b)
        let mine = AUAudioUnitPreset()
        mine.number = -1
        mine.name = "Mine"
        do { try bau.saveUserPreset(mine) } catch { fail("the host could not keep a user preset: \(error)") }
        bau.fullState = emptied
        guard await until(b, seconds: 30, { !names(b.rack, "braids") }) else { fail("B was not emptied") }
        guard let minePreset = bau.userPresets.first(where: { $0.name == "Mine" }) else { fail("the user preset is not listed") }
        bau.currentPreset = minePreset
        guard await until(b, seconds: 60, { names(b.rack, "braids") }) else { fail("the user preset did not come back") }
        _ = await until(b, seconds: 3) { false }
        let fromMine = chord(b)
        try? bau.deleteUserPreset(minePreset)
        // B empty again, as the checks below expect it
        bau.fullState = emptied
        _ = await until(b, seconds: 30) { !names(b.rack, "braids") }
        say(String(format: "B from the kept rack: peak %.3f; from the user preset: peak %.3f", fromKept, fromMine))
        if fromKept <= 0.01 || fromMine <= 0.01 { fail("a preset did not play") }
        // what the host can automate
        let tree = { a.unit.auAudioUnit.parameterTree }
        let count = tree()?.allParameters.count ?? 0
        say("A's parameters: \(count)")
        if count != 1 + 16 * 11 { fail("A offers \(count) parameters, want 177") }
        guard await until(a, seconds: 10, { (tree()?.parameter(withAddress: 110)?.displayName ?? "").hasSuffix("Control 1") == false })
        else { fail("the first chain's controls are not named after its instrument: \(tree()?.parameter(withAddress: 110)?.displayName ?? "?")") }
        say("A's first control: \(tree()!.parameter(withAddress: 110)!.displayName)")
        tree()!.parameter(withAddress: 100)!.value = -60   // (the host's knob)
        _ = await until(a, seconds: 1) { false }
        let knob = chord(a)
        tree()!.parameter(withAddress: 100)!.value = 0
        _ = await until(a, seconds: 1) { false }
        let back = chord(a)
        a.unit.auAudioUnit.scheduleParameterBlock(AUEventSampleTimeImmediate, 0, 100, -60)   // (automation with a block)
        _ = await until(a, seconds: 1) { false }
        let automated = chord(a)
        a.unit.auAudioUnit.scheduleParameterBlock(AUEventSampleTimeImmediate, 0, 100, 0)
        _ = await until(a, seconds: 1) { false }
        say(String(format: "A at -60 dB by the knob: peak %.4f; back at 0 dB: %.3f; at -60 dB by automation: %.4f", knob, back, automated))
        if knob > 0.01 || automated > 0.01 || back <= 0.01 { fail("the chain's volume did not follow the host") }
        // a change in the rack reaches the host: the chain at -6 dB in the state
        if var sa = a.rack, var lay = sa["rack"] as? [String: Any], var chains = lay["chains"] as? [[String: Any]], !chains.isEmpty {
            chains[0]["gain_db"] = -6.0
            lay["chains"] = chains
            sa["rack"] = lay
            var fa = a.unit.auAudioUnit.fullState ?? [:]
            fa["pungRack"] = try! JSONSerialization.data(withJSONObject: sa)
            a.unit.auAudioUnit.fullState = fa
        }
        guard await until(a, seconds: 30, { abs((tree()?.parameter(withAddress: 100)?.value ?? 0) + 6) < 0.01 && names(a.rack, "braids") })
        else { fail("the host's parameter did not follow the rack: \(tree()?.parameter(withAddress: 100)?.value ?? 99)") }
        say("the rack's -6 dB reached the host's parameter")
        // the project saved and opened again: A's state, read back, into a new instance
        guard let saved = a.unit.auAudioUnit.fullState else { fail("A gave no state") }
        let c = await open("C")
        c.unit.auAudioUnit.fullState = saved
        guard await until(c, seconds: 120, { names(c.rack, "braids") }) else { fail("C never took A's state") }
        _ = await until(c, seconds: 3) { false }
        let pc = chord(c)
        say(String(format: "C (A's state) heard peak %.3f", pc))
        if pc <= 0.01 { fail("C was silent") }
        // a chain on a channel hears that channel alone, as a host sends it (the owner in AUM, 2026-12-29: every channel played)
        if var sc = c.rack, var lay = sc["rack"] as? [String: Any], var chains = lay["chains"] as? [[String: Any]], !chains.isEmpty {
            chains[0]["channel"] = 2
            lay["chains"] = chains; sc["rack"] = lay
            var fc = c.unit.auAudioUnit.fullState ?? [:]
            fc["pungRack"] = try! JSONSerialization.data(withJSONObject: sc)
            c.unit.auAudioUnit.fullState = fc
        }
        guard await until(c, seconds: 60, { (((c.rack?["rack"] as? [String: Any])?["chains"] as? [[String: Any]])?.first?["channel"] as? Int) == 2 && names(c.rack, "braids") })
        else { fail("the chain's channel was not taken") }
        _ = await until(c, seconds: 3) { false }
        let one = chord(c, channel: 0), three = chord(c, channel: 2), sixteen = chord(c, channel: 15)
        say(String(format: "C on channel 3: notes on channel 1 peak %.4f, on 3 %.3f, on 16 %.4f", one, three, sixteen))
        if one > 0.001 || sixteen > 0.001 { fail("a chain on channel 3 played another channel") }
        if three <= 0.01 { fail("a chain on channel 3 did not play its own") }
        // the host's transport: TinySID in D, silent while stopped, playing while the host moves
        let clock = HostClock()
        let d = await open("D", clock: clock)
        guard await until(d, seconds: 120, { d.rack != nil }), var sd = d.rack else { fail("D never had a rack") }
        sd["modules"] = [["device": "instrument", "module": "tinysid", "portable": true,
                          "rack": ["chain": 0, "index": 0, "kind": "instrument"], "patch": NSNull()]]
        var fd = d.unit.auAudioUnit.fullState ?? [:]
        fd["pungRack"] = try! JSONSerialization.data(withJSONObject: sd)
        d.unit.auAudioUnit.fullState = fd
        guard await until(d, seconds: 120, { names(d.rack, "tinysid") }) else { fail("D never took TinySID") }
        _ = await until(d, seconds: 3) { false }
        let stopped = d.render(48000 * 2)
        clock.playing = true
        var moving: Float = 0
        for _ in 0..<40 {   // (four seconds, the beat moving with what is rendered)
            moving = max(moving, d.render(4800))
            clock.beat += 4800.0 / 48000 * clock.bpm / 60
        }
        clock.playing = false
        say(String(format: "D (TinySID): host stopped, peak %.4f; host playing, peak %.3f", stopped, moving))
        if stopped > 0.001 { fail("TinySID played with the host stopped") }
        if moving <= 0.01 { fail("TinySID did not play with the host playing") }
        say("HELD: four instances, four racks, the state round trip, notes in place, channels, presets, automation, the host's transport")
        exit(0)
    }

    static func fourCC(_ s: String) -> FourCharCode { s.utf8.reduce(0) { ($0 << 8) | FourCharCode($1) } }
}
