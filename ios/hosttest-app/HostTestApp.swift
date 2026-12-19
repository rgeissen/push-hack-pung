// A host of our own for the Pung Rack (docs/PUNG-IOS.md, step 3), for the simulator where AUM and GarageBand are not:
// it loads the Rack as a host loads an AUv3 instrument (AVAudioUnit, out of process), renders it offline at 48 kHz,
// waits until the Rack has an instrument on its first chain (the Mac puts one there through the Rack's page), plays a
// chord through the host's MIDI path and says on its console how loud it heard it. xcrun simctl launch --console.
import AVFoundation
import SwiftUI

@main
struct HostTestApp: App {
    init() { Task.detached { await HostTest.run() } }
    var body: some Scene { WindowGroup { Text("Pung Rack host test") } }
}

enum HostTest {
    static func say(_ s: String) { print("hosttest-app: " + s); fflush(stdout) }

    static func run() async {
        let desc = AudioComponentDescription(componentType: kAudioUnitType_MusicDevice, componentSubType: fourCC("PgRk"),
                                             componentManufacturer: fourCC("Pung"), componentFlags: 0, componentFlagsMask: 0)
        let found = AVAudioUnitComponentManager.shared().components(matching: desc)
        say("components found: \(found.map { $0.name })")
        let unit: AVAudioUnit
        do { unit = try await AVAudioUnit.instantiate(with: desc, options: .loadOutOfProcess) }
        catch { say("FAIL: the Rack did not load: \(error)"); exit(1) }
        say("loaded: \(unit.auAudioUnit.componentName ?? "?")")
        let engine = AVAudioEngine()
        let fmt = AVAudioFormat(standardFormatWithSampleRate: 48000, channels: 2)!
        engine.attach(unit)
        engine.connect(unit, to: engine.mainMixerNode, format: fmt)
        do { try engine.enableManualRenderingMode(.offline, format: fmt, maximumFrameCount: 512); try engine.start() }
        catch { say("FAIL: the engine did not start: \(error)"); exit(1) }
        let buf = AVAudioPCMBuffer(pcmFormat: engine.manualRenderingFormat, frameCapacity: 512)!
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
        // until the Rack's first chain has an instrument (rendered meanwhile, as a host would, at about real time)
        var ready = false
        for _ in 0..<1800 {   // (up to three minutes)
            _ = render(4800)
            if let d = try? Data(contentsOf: URL(string: "http://127.0.0.1:7811/api/rack")!),
               let s = String(data: d, encoding: .utf8), s.contains("\"module\":\"braids\"") { ready = true; break }
            try? await Task.sleep(nanoseconds: 100_000_000)
        }
        say(ready ? "an instrument is on the first chain" : "no instrument after a while: playing anyway")
        _ = render(48000)   // (it settles)
        let midi = unit.auAudioUnit.scheduleMIDIEventBlock!
        for n: UInt8 in [48, 55, 60, 64] { var m: [UInt8] = [0x90, n, 110]; midi(AUEventSampleTimeImmediate, 0, 3, &m) }
        let peak = render(48000 * 2)
        for n: UInt8 in [48, 55, 60, 64] { var m: [UInt8] = [0x80, n, 0]; midi(AUEventSampleTimeImmediate, 0, 3, &m) }
        say(String(format: "the host heard peak %.3f over 2.0 s", peak))
        say(peak > 0.01 ? "HEARD" : "SILENT")
        // the Rack stays loaded a while, so its page can still be asked what it did
        for _ in 0..<900 { _ = render(4800); try? await Task.sleep(nanoseconds: 100_000_000) }
        exit(peak > 0.01 ? 0 : 1)
    }

    static func fourCC(_ s: String) -> FourCharCode { s.utf8.reduce(0) { ($0 << 8) | FourCharCode($1) } }
}
