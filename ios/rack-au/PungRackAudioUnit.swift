// The Pung Rack as an AUv3 (docs/PUNG-IOS.md, "The design", 1 and 4): one instrument component whose chains are a Pung
// Rack. Pung runs once inside this extension's process (libpung.a, started by PungRun); EACH instance of the plugin is
// a rack of its own there (PungRackOpen; racks.go), played by that instance's render calls with the host's notes at
// their own sample (RackRender.m), and kept in the host's project as the stack it is (fullState). The window is the
// instance's rack on its own page (pung://, PungScheme.swift).
import AudioToolbox
import AVFoundation
import CoreAudioKit
import WebKit

// the Rack's own Pung: its folder "Pung", the containing app's instruments (Pung.app/PlugIns/PungRack.appex -> Pung.app).
// It calls nobody (offline): the app synchronizes for it, and the extension may be one of several in one host.
private func startEngine() {
    let appex = Bundle(for: PungRackAudioUnit.self).bundleURL
    PungEngine.start(data: "Pung", appBundle: appex.deletingLastPathComponent().deletingLastPathComponent(), port: 7811,
                     offline: true, playsDefaultRack: false)
}

public class PungRackAudioUnit: AUAudioUnit {
    /// the key of the rack's stack in the host's project (fullState)
    static let stateKey = "pungRack"

    private var outputBus: AUAudioUnitBus!
    private var outputBusArray: AUAudioUnitBusArray!
    private let rr = pung_rr_new()!
    private let rate = UnsafeMutablePointer<Double>.allocate(capacity: 1)
    // where a host gives no buffers of its own: two of the largest block a host may ask for, made once
    private let scratch: [UnsafeMutablePointer<Float>] = (0..<2).map { _ in
        let p = UnsafeMutablePointer<Float>.allocate(capacity: 4096); p.initialize(repeating: 0, count: 4096); return p
    }
    private let lock = NSLock()
    private var rackID: Int32 = 0
    private var kept: Data?          // the host's state while it is not in the rack yet (before the rack is there, or on its way in)
    private var waiting: [(Int32) -> Void] = []
    private var closed = false

    public override init(componentDescription: AudioComponentDescription, options: AudioComponentInstantiationOptions = []) throws {
        rate.initialize(to: 48000)
        try super.init(componentDescription: componentDescription, options: options)
        let format = AVAudioFormat(standardFormatWithSampleRate: 48000, channels: 2)!
        outputBus = try AUAudioUnitBus(format: format)
        outputBus.maximumChannelCount = 2
        outputBusArray = AUAudioUnitBusArray(audioUnit: self, busType: .output, busses: [outputBus])
        startEngine()
        openRack()
    }

    deinit {
        lock.lock(); closed = true; let id = rackID; rackID = 0; lock.unlock()
        pung_rr_set(rr, nil)
        if id != 0 { PungRackClose(id) }
        pung_rr_free(rr)
        rate.deallocate()
        scratch.forEach { $0.deallocate() }
    }

    // the instance's rack, once Pung is up (a moment after the extension starts); the host's state goes in first
    private func openRack() {
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            var id: Int32 = 0
            for _ in 0..<3600 {   // (three minutes)
                id = PungRackOpen()
                if id != 0 || self == nil { break }
                usleep(50_000)
            }
            guard let self else { if id != 0 { PungRackClose(id) }; return }
            self.lock.lock()
            if self.closed || id == 0 { self.lock.unlock(); if id != 0 { PungRackClose(id) }; return }
            self.rackID = id
            let state = self.kept
            self.lock.unlock()
            if let state { self.take(state, into: id) }
            pung_rr_set(self.rr, PungRackRT(id))
            self.lock.lock(); let then = self.waiting; self.waiting = []; self.lock.unlock()
            DispatchQueue.main.async { then.forEach { $0(id) } }
        }
    }

    private func take(_ d: Data, into id: Int32) {
        _ = d.withUnsafeBytes { PungRackSetState(id, $0.baseAddress, Int32($0.count)) }
        lock.lock(); if kept == d { kept = nil }; lock.unlock()   // (a newer one given meanwhile stays kept, and goes in next)
    }

    /// calls back on the main queue with the instance's rack number, once there is one
    func whenRack(_ then: @escaping (Int32) -> Void) {
        lock.lock()
        if rackID != 0 { let id = rackID; lock.unlock(); DispatchQueue.main.async { then(id) }; return }
        waiting.append(then)
        lock.unlock()
    }

    // the host's project keeps the rack as the stack it is: its chains, their instruments and sounds, the mixer. A rack
    // opened on another iPad, or a year later, sounds as it did (an instrument not here is said, and kept: racks.go).
    public override var fullState: [String: Any]? {
        get {
            var s = super.fullState ?? [:]
            lock.lock(); let id = rackID, k = kept; lock.unlock()
            if let k {
                s[Self.stateKey] = k
            } else if id != 0 {
                var p: UnsafeMutableRawPointer?
                let n = PungRackState(id, &p)
                if n >= 0, let p { s[Self.stateKey] = Data(bytes: p, count: Int(n)); free(p) }
            }
            return s
        }
        set {
            super.fullState = newValue
            guard let d = newValue?[Self.stateKey] as? Data else { return }
            lock.lock(); kept = d; let id = rackID; lock.unlock()
            if id != 0 { DispatchQueue.global(qos: .userInitiated).async { [weak self] in self?.take(d, into: id) } }
        }
    }

    public override var outputBusses: AUAudioUnitBusArray { outputBusArray }

    public override func allocateRenderResources() throws {
        try super.allocateRenderResources()
        let frames = Int(maximumFramesToRender)
        if frames > 4096 { throw NSError(domain: NSOSStatusErrorDomain, code: Int(kAudioUnitErr_TooManyFramesToProcess)) }
        rate.pointee = outputBus.format.sampleRate
    }

    public override var internalRenderBlock: AUInternalRenderBlock {
        let scratch = self.scratch, rr = self.rr, rate = self.rate
        return { _, timestamp, frameCount, _, outputData, events, _ in
            let abl = UnsafeMutableAudioBufferListPointer(outputData)
            guard abl.count >= 2 else { return kAudioUnitErr_FormatNotSupported }
            if abl[0].mData == nil {   // (no buffers from the host: ours)
                abl[0].mData = UnsafeMutableRawPointer(scratch[0])
                abl[1].mData = UnsafeMutableRawPointer(scratch[1])
            }
            guard let l = abl[0].mData?.assumingMemoryBound(to: Float.self),
                  let r = abl[1].mData?.assumingMemoryBound(to: Float.self) else { return kAudioUnitErr_InvalidParameter }
            pung_rr_render(rr, l, r, Int32(frameCount), rate.pointee, AUEventSampleTime(timestamp.pointee.mSampleTime), events)
            return noErr
        }
    }
}

public class PungRackViewController: AUViewController, AUAudioUnitFactory {
    private var web: WKWebView?
    private var unit: PungRackAudioUnit?

    public func createAudioUnit(with componentDescription: AudioComponentDescription) throws -> AUAudioUnit {
        let u = try PungRackAudioUnit(componentDescription: componentDescription, options: [])
        DispatchQueue.main.async { self.unit = u; self.show() }
        return u
    }

    // the window is this instance's rack on the Rack's own page (its chains, the dock, an instrument's panel), served by
    // Pung in this process (pung://pung/?rack=<n>#rack)
    public override func viewDidLoad() {
        super.viewDidLoad()
        let w = PungScheme.webView(frame: view.bounds)
        w.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(w)
        web = w
        show()
    }

    private func show() {
        guard let w = web, let u = unit else { return }
        u.whenRack { id in w.load(URLRequest(url: PungScheme.rack(id))) }
    }
}
