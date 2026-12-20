// The Pung Rack as an AUv3 (docs/PUNG-IOS.md, "The shape"): one instrument component whose chains are Pung's Rack. Pung
// runs inside this extension's process (libpung.a, started once by PungRun); the host's render calls play the Rack
// (pung_host_render), the host's MIDI goes to its chains (pung_host_midi), and the window is the Rack's own page.
import AudioToolbox
import AVFoundation
import CoreAudioKit
import WebKit

// the Rack's own Pung: its folder "Pung", the containing app's instruments (Pung.app/PlugIns/PungRack.appex -> Pung.app)
private func startEngine() {
    let appex = Bundle(for: PungRackAudioUnit.self).bundleURL
    PungEngine.start(data: "Pung", appBundle: appex.deletingLastPathComponent().deletingLastPathComponent(), port: 7811, offline: true)
}

public class PungRackAudioUnit: AUAudioUnit {
    private var outputBus: AUAudioUnitBus!
    private var outputBusArray: AUAudioUnitBusArray!
    // where a host gives no buffers of its own: two of the largest block a host may ask for, made once
    private let scratch: [UnsafeMutablePointer<Float>] = (0..<2).map { _ in
        let p = UnsafeMutablePointer<Float>.allocate(capacity: 4096); p.initialize(repeating: 0, count: 4096); return p
    }

    public override init(componentDescription: AudioComponentDescription, options: AudioComponentInstantiationOptions = []) throws {
        try super.init(componentDescription: componentDescription, options: options)
        let format = AVAudioFormat(standardFormatWithSampleRate: 48000, channels: 2)!
        outputBus = try AUAudioUnitBus(format: format)
        outputBus.maximumChannelCount = 2
        outputBusArray = AUAudioUnitBusArray(audioUnit: self, busType: .output, busses: [outputBus])
        startEngine()
    }

    public override var outputBusses: AUAudioUnitBusArray { outputBusArray }

    public override func allocateRenderResources() throws {
        try super.allocateRenderResources()
        let frames = Int(maximumFramesToRender)
        pung_host_format(outputBus.format.sampleRate, Int32(frames))
        if frames > 4096 { throw NSError(domain: NSOSStatusErrorDomain, code: Int(kAudioUnitErr_TooManyFramesToProcess)) }
    }

    public override var internalRenderBlock: AUInternalRenderBlock {
        let scratch = self.scratch
        return { _, _, frameCount, _, outputData, realtimeEventListHead, _ in
            // the host's MIDI for this block, before it is rendered
            var ev = realtimeEventListHead
            while let e = ev {
                if e.pointee.head.eventType == .MIDI || e.pointee.head.eventType == .midiSysEx {
                    withUnsafePointer(to: e.pointee.MIDI.data) { p in
                        p.withMemoryRebound(to: UInt8.self, capacity: 3) { pung_host_midi($0, Int32(e.pointee.MIDI.length)) }
                    }
                }
                ev = UnsafePointer(e.pointee.head.next)
            }
            let abl = UnsafeMutableAudioBufferListPointer(outputData)
            guard abl.count >= 2 else { return kAudioUnitErr_FormatNotSupported }
            if abl[0].mData == nil {   // (no buffers from the host: ours)
                abl[0].mData = UnsafeMutableRawPointer(scratch[0])
                abl[1].mData = UnsafeMutableRawPointer(scratch[1])
            }
            guard let l = abl[0].mData?.assumingMemoryBound(to: Float.self),
                  let r = abl[1].mData?.assumingMemoryBound(to: Float.self) else { return kAudioUnitErr_InvalidParameter }
            pung_host_render(l, r, Int32(frameCount))
            return noErr
        }
    }
}

public class PungRackViewController: AUViewController, AUAudioUnitFactory {
    private var web: WKWebView?

    public func createAudioUnit(with componentDescription: AudioComponentDescription) throws -> AUAudioUnit {
        return try PungRackAudioUnit(componentDescription: componentDescription, options: [])
    }

    // the window is the Rack's own page (its chains, the dock, an instrument's panel), served by Pung in this process
    public override func viewDidLoad() {
        super.viewDidLoad()
        startEngine()
        let w = PungScheme.webView(frame: view.bounds)
        w.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(w)
        web = w
        w.load(URLRequest(url: PungScheme.rack))
    }
}
