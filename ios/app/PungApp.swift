// The Pung app on an iPad (docs/PUNG-IOS.md): the Pung Rack playing without a host, as Pung.app is the Rack's door on a
// Mac. Pung runs in this process (its own data folder "PungApp"; presets, stacks, racks and samples shared with the
// Rack's extension: PungEngine.swift); the iPad's audio output plays the Rack (pung_host_render from an
// AVAudioSourceNode), every MIDI keyboard the iPad sees plays its chains (pung_host_midi), and the window is the Rack,
// native (ios/shared/Rack), as the plugin's is.
import AVFoundation
import CoreMIDI
import SwiftUI
import WebKit

@main
struct PungApp: App {
    @Environment(\.scenePhase) private var phase
    init() {
        SyncInBackground.register()   // (before the app finishes launching, as iOS wants it)
        // (a UI test's run plays in a folder of its own, made fresh: the player's rack is never touched by it)
        let testing = ProcessInfo.processInfo.arguments.contains("-pung-uitest")
        if testing && !ProcessInfo.processInfo.arguments.contains("-pung-uitest-again") { try? FileManager.default.removeItem(at: PungEngine.group.appendingPathComponent("PungAppUITest")) }
        // (offline in a test, unless the test gives it a stage to join: ios/rack-uitests, testAnIPadJoinsItsPlayersAccount)
        let staged = ProcessInfo.processInfo.environment["PUNG_ACCOUNT_URL"] != nil
        // (the first start, or the first after an update, plays the ride: decided before Pung writes its rack)
        Self.moment = LaunchMoment.decide(dataFolder: PungEngine.group.appendingPathComponent(testing ? "PungAppUITest" : "PungApp"))
        PungEngine.start(data: testing ? "PungAppUITest" : "PungApp", appBundle: Bundle.main.bundleURL, port: 7812,
                         offline: testing && !staged, playsDefaultRack: true)
        RackAudio.shared.start()
        RackMIDI.shared.start()
    }
    /// this start: the first, the first after an update (both ride: LaunchRide.swift), or an ordinary one
    static var moment = LaunchMoment.ordinary

    /// a UI test's look (-pung-look dark|light): the simulator's own setting did not reach the app in a test run
    /// (ios/rack-uitests, testTheRackOverviewForTheOwner); a player's iPad decides it as always (nil)
    static var testLook: ColorScheme? {
        let a = ProcessInfo.processInfo.arguments
        guard a.contains("-pung-uitest"), let i = a.firstIndex(of: "-pung-look"), i + 1 < a.count else { return nil }
        return a[i + 1] == "dark" ? .dark : a[i + 1] == "light" ? .light : nil
    }

    var body: some Scene {
        WindowGroup { AppRoot().preferredColorScheme(Self.testLook) }
            .onChange(of: phase) { _, p in
                if p == .background { SyncInBackground.schedule() }
                if p == .active { SyncMonitor.shared.start() } else { SyncMonitor.shared.stop() }
            }
    }
}

/// the app's window: its Rack (native) and the iPad's own deployment site, the sections of Pung's own page that every
/// Pung has, in that page's order (docs/PUNG-IOS.md, 5a: consistency across deployments, the owner's imperative)
struct AppRoot: View {
    enum Tab: Hashable { case rack, page(PageSection) }
    @State private var tab = Tab.rack
    @State private var store = RackStore(base: "/api/rack")
    @ObservedObject private var join = SyncJoin.shared
    /// the sections' rail open (names) or folded (icons alone), as the player left it
    @AppStorage("pung.sections.open") private var railOpen = true
    /// the ride over everything, once per new Pung (LaunchRide.swift)
    @State private var launch = PungApp.moment

    var body: some View {
        HStack(spacing: 0) {
            SectionRail(tab: $tab, open: $railOpen, store: store)
            tabs
        }
            // The keyboard takes no room from the window: what is typed into stands in a sheet or in a page, which make room
            // themselves. Left to itself the window kept the keyboard's room after another app was in front, with no
            // keyboard there: the rail and the Rack ended half way down and the rest was black (the owner's iPad, build 30).
            .ignoresSafeArea(.keyboard)
            .accessibilityHidden(launch != .ordinary)   // (while the ride covers it, VoiceOver reads the ride alone)
            .overlay {
                if launch != .ordinary {
                    LaunchRide(moment: launch, store: store) { launch = .ordinary }
                }
            }
            .tint(RackLook.sound)
            .sheet(isPresented: Binding(get: { join.step == .explaining || join.step == .joining }, set: { if !$0 && join.step == .explaining { join.cancel() } })) {
                SyncExplain()
            }
            .alert(alertTitle, isPresented: Binding(get: { alertTitle != "" }, set: { if !$0 { join.cancel() } })) {
                Button("OK", role: .cancel) { join.cancel() }
            } message: { Text(alertText) }
            // pung.live's "Open in the Pung app" (Deployments, on this iPad): the app at Setup's Sharing
            .onOpenURL { url in
                if url.scheme == PungSite.callbackScheme, url.host == "setup" { tab = .page(.setup) }
            }
            .onAppear {
                // the player's appearance on every window (a UI test's look wins: testLook)
                if let t = PungApp.testLook { applyAppearance(t == .dark ? .dark : .light) } else { applyAppearance() }
                PageHost.shared.onMessage = { m in
                    if m["do"] as? String == "join" { SyncJoin.shared.start() }
                }
            }
    }

    /// the sections themselves: a TabView keeps each one as it was left (a page's place, the Rack's view); its own bar is
    /// hidden, the rail beside it chooses (iPadOS's adaptive sidebar folds to a bar on top, never to icons: build 7)
    private var tabs: some View {
        TabView(selection: $tab) {
            // Live on an iPad: each Pung Rack open in a host (LiveView.swift; the owner, 2026-12-20), not Pung's page for a
            // DAW, which told an iPad to open Live's browser
            LiveView(openRack: { tab = .rack })
                .toolbar(.hidden, for: .tabBar)
                .tabItem { Label(PageSection.live.title, systemImage: PageSection.live.symbol) }.tag(Tab.page(.live))
            RackScreen(store: store, openSync: { tab = .page(.setup) })
                .toolbar(.hidden, for: .tabBar)
                .tabItem { Label("Rack", systemImage: SectionRail.rackSymbol) }.tag(Tab.rack)
            ForEach([PageSection.instruments, .presets, .stacks, .setup]) { page($0) }
        }
    }

    private func page(_ s: PageSection) -> some View {
        PageTab(section: s).ignoresSafeArea(edges: .bottom)
            .toolbar(.hidden, for: .tabBar)
            .tabItem { Label(s.title, systemImage: s.symbol) }.tag(Tab.page(s))
    }

    private var alertTitle: String {
        switch join.step {
        case .joined: "In step"
        case .failed: "Not joined"
        default: ""
        }
    }
    private var alertText: String {
        switch join.step {
        case .joined(let name): "This iPad is in \(name)'s account. Your presets, stacks, racks and instrument files are in step between your own Pungs."
        case .failed(let why): why
        default: ""
        }
    }
}

/// the iPad's audio output: the Rack is rendered block by block on the output's own thread
final class RackAudio {
    static let shared = RackAudio()
    private let engine = AVAudioEngine()

    func start() {
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playback, mode: .default, options: [.mixWithOthers])
        try? session.setPreferredIOBufferDuration(256.0 / 48000.0)
        try? session.setActive(true)   // (the output says its format only then)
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
        engine.prepare()   // (it plays from the app's first moment in front: a start of iOS's own for the sync needs no sound)
        // (asked of the application, not of the scene's phase, which says nothing of the first moment in front)
        NotificationCenter.default.addObserver(forName: UIApplication.didBecomeActiveNotification, object: nil, queue: .main) { [weak self] _ in self?.back() }
        NotificationCenter.default.addObserver(forName: UIApplication.didEnterBackgroundNotification, object: nil, queue: .main) { [weak self] _ in self?.left() }
        // (another app took the audio, a call came: the engine is started again when it may)
        NotificationCenter.default.addObserver(forName: AVAudioSession.interruptionNotification, object: nil, queue: .main) { [weak self] n in
            if let v = n.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt, AVAudioSession.InterruptionType(rawValue: v) == .ended, self?.playing == true {
                try? AVAudioSession.sharedInstance().setActive(true)
                try? self?.engine.start()
            }
        }
    }

    private static func log(_ s: String) { fputs(s + "\n", stderr) }   // (into Pung's own log: PungEngine)

    /// the Rack is to be heard: in front, and after it was left where its player switched that on
    private var playing = false

    /// "Run in background", in Setup (off unless the player says so; the owner, 2026-12-22): Pung's own settings hold it
    static var runsInBackground: Bool {
        let (_, d) = PungScheme.call("GET", "/api/settings")
        let s = (try? JSONSerialization.jsonObject(with: d) as? [String: Any])?["settings"] as? [String: Any]
        return s?["run_in_background"] as? Bool ?? false
    }

    /// the player is back, or here for the first time
    func back() {
        if playing { return }
        playing = true
        try? AVAudioSession.sharedInstance().setActive(true)
        engine.mainMixerNode.outputVolume = 1
        do { try engine.start(); Self.log("the Rack plays") } catch { Self.log("the Rack cannot play: \(error)") }
    }

    /// the player left: silent from here on, every note let go, and iOS may put the app to sleep; not where they want it to
    /// play on
    func left() {
        if !playing || Self.runsInBackground { return }
        playing = false
        engine.mainMixerNode.outputVolume = 0
        let task = UIApplication.shared.beginBackgroundTask()
        DispatchQueue.global(qos: .userInitiated).async {
            _ = PungScheme.call("POST", "/api/rack/panic")
            usleep(80_000)   // (the last blocks go out silent: no click, and the notes' ends are rendered)
            DispatchQueue.main.async {
                if !self.playing {   // (not back again already)
                    self.engine.pause()
                    try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
                    Self.log("the Rack is silent: Pung was left")
                }
                UIApplication.shared.endBackgroundTask(task)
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
            // (read where they lie: a packet is as long as it says, and a copy of one holds not all of what follows it)
            for p in list.unsafeSequence() {
                let n = Int(p.pointee.length)
                guard n > 0 else { continue }
                pung_host_midi(UnsafeRawPointer(p).advanced(by: MemoryLayout<MIDIPacket>.offset(of: \MIDIPacket.data)!).assumingMemoryBound(to: UInt8.self), Int32(n))
            }
        }
        connectAll()
    }

    private func connectAll() {
        for i in 0..<MIDIGetNumberOfSources() { MIDIPortConnectSource(port, MIDIGetSource(i), nil) }
    }
}
