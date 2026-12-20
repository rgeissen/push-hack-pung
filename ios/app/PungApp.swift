// The Pung app on an iPad (docs/PUNG-IOS.md): the Pung Rack playing without a host, as Pung.app is the Rack's door on a
// Mac. Pung runs in this process (its own data folder "PungApp"; presets, stacks, racks and samples shared with the
// Rack's extension: PungEngine.swift); the iPad's audio output plays the Rack (pung_host_render from an
// AVAudioSourceNode), every MIDI keyboard the iPad sees plays its chains (pung_host_midi), and the window is Pung's
// own page on the Rack.
import AVFoundation
import CoreMIDI
import SwiftUI
import WebKit

@main
struct PungApp: App {
    init() {
        PungEngine.start(data: "PungApp", appBundle: Bundle.main.bundleURL, port: 7812, offline: false, playsDefaultRack: true)
        RackAudio.shared.start()
        RackMIDI.shared.start()
    }
    var body: some Scene {
        WindowGroup { PungPage().ignoresSafeArea(edges: .bottom).background(Color(red: 0.055, green: 0.055, blue: 0.06)) }
    }
}

/// Pung's own page, on the Rack (pung://: no port, PungScheme.swift)
struct PungPage: UIViewRepresentable {
    func makeUIView(context: Context) -> WKWebView {
        let w = PungScheme.webView(frame: .zero)
        w.load(URLRequest(url: PungScheme.rack))
        return w
    }
    func updateUIView(_ uiView: WKWebView, context: Context) {}
}

/// the iPad's audio output: the Rack is rendered block by block on the output's own thread
final class RackAudio {
    static let shared = RackAudio()
    private let engine = AVAudioEngine()

    func start() {
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playback, mode: .default, options: [.mixWithOthers])
        try? session.setPreferredIOBufferDuration(256.0 / 48000.0)
        try? session.setActive(true)
        let out = engine.outputNode.outputFormat(forBus: 0)
        let rate = out.sampleRate > 0 ? out.sampleRate : 48000
        let fmt = AVAudioFormat(standardFormatWithSampleRate: rate, channels: 2)!
        pung_host_format(rate, 4096)
        let src = AVAudioSourceNode(format: fmt) { _, _, frames, abl -> OSStatus in
            let b = UnsafeMutableAudioBufferListPointer(abl)
            guard b.count >= 2, let l = b[0].mData?.assumingMemoryBound(to: Float.self),
                  let r = b[1].mData?.assumingMemoryBound(to: Float.self) else { return noErr }
            pung_host_render(l, r, Int32(frames))
            return noErr
        }
        engine.attach(src)
        engine.connect(src, to: engine.mainMixerNode, format: fmt)
        try? engine.start()
        // (another app took the audio, a call came: the engine is started again when it may)
        NotificationCenter.default.addObserver(forName: AVAudioSession.interruptionNotification, object: nil, queue: .main) { [weak self] n in
            if let v = n.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt, AVAudioSession.InterruptionType(rawValue: v) == .ended {
                try? AVAudioSession.sharedInstance().setActive(true)
                try? self?.engine.start()
            }
        }
    }
}

/// every MIDI source the iPad has (a USB keyboard, a Bluetooth one once paired, another app's output), into the Rack
final class RackMIDI {
    static let shared = RackMIDI()
    private var client = MIDIClientRef()
    private var port = MIDIPortRef()

    func start() {
        MIDIClientCreateWithBlock("Pung" as CFString, &client) { [weak self] n in
            if n.pointee.messageID == .msgSetupChanged { self?.connectAll() }   // (a keyboard plugged in, or out)
        }
        MIDIInputPortCreateWithBlock(client, "Pung Rack" as CFString, &port) { list, _ in
            var p = list.pointee.packet
            for _ in 0..<list.pointee.numPackets {
                let n = Int(p.length)
                withUnsafeBytes(of: p.data) { raw in
                    if let base = raw.baseAddress { pung_host_midi(base.assumingMemoryBound(to: UInt8.self), Int32(min(n, 256))) }
                }
                p = MIDIPacketNext(&p).pointee
            }
        }
        connectAll()
    }

    private func connectAll() {
        for i in 0..<MIDIGetNumberOfSources() { MIDIPortConnectSource(port, MIDIGetSource(i), nil) }
    }
}
