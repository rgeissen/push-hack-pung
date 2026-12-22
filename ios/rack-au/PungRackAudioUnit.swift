// The Pung Rack as an AUv3 (docs/PUNG-IOS.md, "The design", 1 and 4): one instrument component whose chains are a Pung
// Rack. Pung runs once inside this extension's process (libpung.a, started by PungRun); EACH instance of the plugin is
// a rack of its own there (PungRackOpen; racks.go), played by that instance's render calls with the host's notes at
// their own sample (RackRender.m), and kept in the host's project as the stack it is (fullState). The window is the
// instance's rack on its own page (pung://, PungScheme.swift).
import AudioToolbox
import AVFoundation
import CoreAudioKit
import SwiftUI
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
    /// where a host gives no buffers of its own: two of the largest block it said it will ask for (allocateRenderResources).
    /// Any size: the rack renders a large block in pieces of its own (RackRender.m). Up to build 8 a host asking more
    /// than 4096 frames was refused: the simulator's own output does, and so may a host exporting a song.
    private final class Scratch {
        private(set) var l: UnsafeMutablePointer<Float>, r: UnsafeMutablePointer<Float>
        private(set) var size: Int
        init(_ n: Int) { size = n; l = Self.make(n); r = Self.make(n) }
        private static func make(_ n: Int) -> UnsafeMutablePointer<Float> {
            let p = UnsafeMutablePointer<Float>.allocate(capacity: n); p.initialize(repeating: 0, count: n); return p
        }
        /// made larger while nothing renders (before the render resources are there)
        func ensure(_ n: Int) {
            guard n > size else { return }
            l.deallocate(); r.deallocate()
            size = n; l = Self.make(n); r = Self.make(n)
        }
        deinit { l.deallocate(); r.deallocate() }
    }
    private let scratch = Scratch(4096)
    /// what the host tells of its time (set before the render resources: AUAudioUnit's musicalContextBlock and
    /// transportStateBlock), read by the render block
    private final class HostTime {
        var context: AUHostMusicalContextBlock?
        var transport: AUHostTransportStateBlock?
    }
    private let time = HostTime()
    /// what the host can automate (RackParams.swift)
    private let params = RackParams()
    private let lock = NSLock()
    private var rackID: Int32 = 0
    private var kept: Data?          // the host's state while it is not in the rack yet (before the rack is there, or on its way in)
    private var waiting: [(Int32) -> Void] = []
    private var closed = false
    /// the note that tells the app this rack is open in a host (Live, RackLive.swift)
    private var presence: LivePresence?

    public override init(componentDescription: AudioComponentDescription, options: AudioComponentInstantiationOptions = []) throws {
        rate.initialize(to: 48000)
        try super.init(componentDescription: componentDescription, options: options)
        let format = AVAudioFormat(standardFormatWithSampleRate: 48000, channels: 2)!
        outputBus = try AUAudioUnitBus(format: format)
        outputBus.maximumChannelCount = 2
        outputBusArray = AUAudioUnitBusArray(audioUnit: self, busType: .output, busses: [outputBus])
        parameterTree = params.tree
        params.treeChanged = { [weak self] t in self?.parameterTree = t }
        startEngine()
        openRack()
    }

    deinit {
        keptTimer?.cancel()
        presence?.stop()
        lock.lock(); closed = true; let id = rackID; rackID = 0; lock.unlock()
        pung_rr_set(rr, nil)
        if id != 0 { PungRackClose(id) }
        pung_rr_free(rr)
        rate.deallocate()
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
            self.params.start(rack: id, render: self.rr)
            self.watchKept(id)
            let note = LivePresence(rack: id)
            self.lock.lock(); if self.closed { note.stop() } else { self.presence = note }; self.lock.unlock()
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

    // ---- presets: the player's kept racks as the plugin's own, and the host's user presets ----------------------------
    // A rack the player kept (Pung's Rack, the app's or any instance's: one library in the App Group) is offered by its
    // name as one of the plugin's presets; choosing it opens it into this instance. The host keeps user presets itself
    // (supportsUserPresets: the rack's state, as fullState carries it).
    private var library = [(name: String, file: String)]()
    private var current: AUAudioUnitPreset?
    private var keptTimer: DispatchSourceTimer?

    public override var supportsUserPresets: Bool { true }

    public override var factoryPresets: [AUAudioUnitPreset]? {
        lock.lock(); defer { lock.unlock() }
        return library.enumerated().map { i, k in let p = AUAudioUnitPreset(); p.number = i; p.name = k.name; return p }
    }

    public override var currentPreset: AUAudioUnitPreset? {
        get { lock.lock(); defer { lock.unlock() }; return current }
        set {
            guard let p = newValue else { lock.lock(); current = nil; lock.unlock(); return }
            if p.number < 0 {
                if let s = try? presetState(for: p) { fullState = s }   // (a user preset: the host's own)
            } else {
                lock.lock()
                let file = library.first { $0.name == p.name }?.file ?? (p.number < library.count ? library[p.number].file : nil)
                let id = rackID
                lock.unlock()
                if let file, id != 0 {
                    DispatchQueue.global(qos: .userInitiated).async {
                        let enc = file.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed.subtracting(CharacterSet(charactersIn: "/"))) ?? file
                        _ = PungScheme.call("POST", "/api/racks/\(id)/saved/\(enc)/open", Data("{}".utf8))
                    }
                }
            }
            lock.lock(); current = p; lock.unlock()
        }
    }

    // the kept racks, read again now and then (another instance, the app or a peer may have kept one)
    private func watchKept(_ id: Int32) {
        let t = DispatchSource.makeTimerSource(queue: .global(qos: .utility))
        t.schedule(deadline: .now(), repeating: 5)
        t.setEventHandler { [weak self] in
            guard let self else { return }
            let (code, body) = PungScheme.call("GET", "/api/racks/\(id)/saved")
            guard code == 200, let j = try? JSONSerialization.jsonObject(with: body) as? [String: Any],
                  let rows = j["saved"] as? [[String: Any]] else { return }
            let now = rows.compactMap { r -> (name: String, file: String)? in
                guard let f = r["file"] as? String else { return nil }
                let n = (r["name"] as? String).flatMap { $0.isEmpty ? nil : $0 } ?? f
                return (n, f)
            }.sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }   // (stable numbers while nothing changes)
            self.lock.lock()
            let changed = now.map { $0.file } != self.library.map { $0.file } || now.map { $0.name } != self.library.map { $0.name }
            self.lock.unlock()
            if changed {
                DispatchQueue.main.async {
                    self.willChangeValue(forKey: "factoryPresets")
                    self.lock.lock(); self.library = now; self.lock.unlock()
                    self.didChangeValue(forKey: "factoryPresets")
                }
            }
        }
        t.resume()
        keptTimer = t
    }

    public override var outputBusses: AUAudioUnitBusArray { outputBusArray }

    public override func allocateRenderResources() throws {
        try super.allocateRenderResources()
        scratch.ensure(Int(maximumFramesToRender))
        rate.pointee = outputBus.format.sampleRate
        time.context = musicalContextBlock
        time.transport = transportStateBlock
    }

    public override var internalRenderBlock: AUInternalRenderBlock {
        let scratch = self.scratch, rr = self.rr, rate = self.rate, time = self.time
        return { _, timestamp, frameCount, _, outputData, events, _ in
            // the host's tempo, beat and transport, for the instruments (a host that tells none: the Rack's own)
            if let context = time.context {
                var bpm = 0.0, beat = 0.0
                if context(&bpm, nil, nil, &beat, nil, nil) {
                    var flags = AUHostTransportStateFlags()
                    let told = time.transport?(&flags, nil, nil, nil) ?? false
                    pung_rr_transport(bpm, beat, (told && flags.contains(.moving)) ? 1 : 0)
                }
            }
            let abl = UnsafeMutableAudioBufferListPointer(outputData)
            guard abl.count >= 2 else { return kAudioUnitErr_FormatNotSupported }
            if abl[0].mData == nil {   // (no buffers from the host: ours, as large as it said it would ask)
                if Int(frameCount) > scratch.size { return kAudioUnitErr_TooManyFramesToProcess }
                abl[0].mData = UnsafeMutableRawPointer(scratch.l)
                abl[1].mData = UnsafeMutableRawPointer(scratch.r)
            }
            guard let l = abl[0].mData?.assumingMemoryBound(to: Float.self),
                  let r = abl[1].mData?.assumingMemoryBound(to: Float.self) else { return kAudioUnitErr_InvalidParameter }
            pung_rr_render(rr, l, r, Int32(frameCount), rate.pointee, AUEventSampleTime(timestamp.pointee.mSampleTime), events)
            return noErr
        }
    }
}

public class PungRackViewController: AUViewController, AUAudioUnitFactory {
    private var unit: PungRackAudioUnit?
    private var shown: UIViewController?

    public func createAudioUnit(with componentDescription: AudioComponentDescription) throws -> AUAudioUnit {
        let u = try PungRackAudioUnit(componentDescription: componentDescription, options: [])
        DispatchQueue.main.async { self.unit = u; self.show() }
        return u
    }

    // the window: this instance's rack, native (ios/shared/Rack: Split, the owner's choice), Pung's own panel for each
    // instrument inside it; while Pung starts, that is said
    public override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = UIColor(RackLook.ground)   // (Pung's ground in the look the player chose, not dark always)
        PungAppearance.apply(to: view)
        put(UIHostingController(rootView: RackWaiting()))
        show()
    }

    // the appearance the player chose in the Pung app (Appearance.swift): read again each time a host shows the window,
    // as the app may have changed it meanwhile (another process: no notice reaches this one)
    public override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        PungAppearance.apply(to: view)
        PungLook.shared.read()
    }

    public override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        PungAppearance.apply(to: view)   // (the window exists only now: a host puts the view in it after viewWillAppear)
    }

    private func show() {
        guard isViewLoaded, let u = unit else { return }
        u.whenRack { [weak self] id in
            self?.put(UIHostingController(rootView: RackScreen(store: RackStore(base: "/api/racks/\(id)"))))
        }
    }

    private func put(_ vc: UIViewController) {
        if let old = shown { old.willMove(toParent: nil); old.view.removeFromSuperview(); old.removeFromParent() }
        addChild(vc)
        vc.view.frame = view.bounds
        vc.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(vc.view)
        vc.didMove(toParent: self)
        shown = vc
    }
}
