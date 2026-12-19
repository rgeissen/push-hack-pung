// The Pung Rack as an AUv3 (docs/PUNG-IOS.md, "The shape"): one instrument component whose chains are Pung's Rack. Pung
// runs inside this extension's process (libpung.a, started once by PungRun); the host's render calls play the Rack
// (pung_host_render), the host's MIDI goes to its chains (pung_host_midi), and the window is the Rack's own page.
import AudioToolbox
import AVFoundation
import CoreAudioKit
import WebKit

enum PungEngine {
    static let port = 7811   // (Pung's page inside the extension: the window loads it; one Pung per extension process)
    private static var started = false

    // Pung once per process: its data in the extension's own container (the App Group's when the app shares it), its
    // instruments in the extension's bundle, the Rack on from the first start
    static func start() {
        if started { return }
        started = true
        let fm = FileManager.default
        let base = fm.containerURL(forSecurityApplicationGroupIdentifier: "group.live.pung")
            ?? fm.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        let data = base.appendingPathComponent("Pung", isDirectory: true)
        try? fm.createDirectory(at: data, withIntermediateDirectories: true)
        let rackOn = data.appendingPathComponent("rack-on")
        if !fm.fileExists(atPath: data.appendingPathComponent("rack.json").path) {
            try? "a Pung Rack in a host plays from the start\n".write(to: rackOn, atomically: true, encoding: .utf8)
        }
        let bundle = Bundle(for: PungRackAudioUnit.self)
        // the instruments are the containing app's (ios/embed-instruments.sh): Pung.app/PlugIns/PungRack.appex -> Pung.app
        let modules = bundle.bundleURL.deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("modules").path
        let config = data.appendingPathComponent("hack.json")
        let hack = "{\"id\":\"pung\",\"name\":\"Pung\",\"port\":\(port)}"
        try? hack.write(to: config, atomically: true, encoding: .utf8)
        let sock = (NSTemporaryDirectory() as NSString).appendingPathComponent("d.sock")
        // what the chain host and the instruments print (C's stdout and stderr) into Pung's log: an extension keeps neither
        let logPath = data.appendingPathComponent("pung.log").path
        let fd = open(logPath, O_WRONLY | O_APPEND | O_CREAT, 0o644)
        if fd >= 0 { fflush(stdout); dup2(fd, 1); dup2(fd, 2); close(fd); setvbuf(stdout, nil, _IOLBF, 0) }
        setenv("PUNG_DATA", data.path, 1)
        setenv("PUNG_NO_SUPERVISOR", "1", 1)
        let args = ["-config", config.path, "-modules", modules, "-data", data.path, "-presets", "", "-socket", sock,
                    "-log", data.appendingPathComponent("pung.log").path]
            .joined(separator: "\u{1f}")
        args.withCString { PungRun(UnsafeMutablePointer(mutating: $0)) }
    }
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
        PungEngine.start()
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
        PungEngine.start()
        let w = WKWebView(frame: view.bounds)
        w.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        w.isOpaque = false
        w.backgroundColor = UIColor(red: 0.055, green: 0.055, blue: 0.06, alpha: 1)
        view.addSubview(w)
        web = w
        load(after: 0)
    }

    private func load(after seconds: Double) {   // (Pung's page answers a moment after Pung starts)
        DispatchQueue.main.asyncAfter(deadline: .now() + seconds) { [weak self] in
            guard let self, let w = self.web else { return }
            URLSession.shared.dataTask(with: URL(string: "http://127.0.0.1:\(PungEngine.port)/api/status")!) { _, resp, _ in
                DispatchQueue.main.async {
                    if (resp as? HTTPURLResponse)?.statusCode == 200 {
                        w.load(URLRequest(url: URL(string: "http://127.0.0.1:\(PungEngine.port)/#rack")!))
                    } else {
                        self.load(after: 0.5)
                    }
                }
            }.resume()
        }
    }
}
