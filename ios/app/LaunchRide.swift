// The ride, once per new Pung (the mockups of 2026-12-20, "Pung on iPad: identity", boards Launch and Update): the
// first start of the app and the first after an update, as the Push shows it once after a new Pung is installed
// (core's bootride.go). It fills a wait that exists anyway, Pung waking its instruments, and adds none: it ends when
// the ride is through AND the Rack is ready, and a press ends it as soon as the Rack is. An ordinary start opens
// straight on the Rack. Where motion is turned down the logo stands as drawn and the screen goes as soon as it may.
// Never a sound.
import SwiftUI

enum LaunchMoment: Equatable {
    case first, update(from: String), ordinary

    /// which start this is, decided once before Pung starts (a Pung that had a rack before is an update, even from a
    /// build that kept no note of the ride: builds up to 9)
    static func decide(dataFolder: URL) -> LaunchMoment {
        let a = ProcessInfo.processInfo.arguments
        if a.contains("-pung-uitest") {
            if a.contains("-pung-ride-first") { return .first }
            if a.contains("-pung-ride-update") { return .update(from: "0.19.0 (9)") }
            return .ordinary
        }
        let seen = UserDefaults.standard.string(forKey: key)
        UserDefaults.standard.set(PungVersion.full, forKey: key)
        if seen == PungVersion.full { return .ordinary }
        if let seen { return .update(from: seen) }
        return FileManager.default.fileExists(atPath: dataFolder.appendingPathComponent("rack.json").path) ? .update(from: "") : .first
    }
    private static let key = "pung.ride.seen"
}

enum PungVersion {
    static var short: String { Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "" }
    static var build: String { Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "" }
    static var full: String { "\(short) (\(build))" }

    /// how many instruments this iPad carries (every kind: Sound, Audio FX, MIDI FX), counted in the app itself
    static let instruments: Int = {
        let root = Bundle.main.bundleURL.appendingPathComponent("modules")
        guard let e = FileManager.default.enumerator(at: root, includingPropertiesForKeys: nil) else { return 0 }
        var n = 0
        for case let u as URL in e where u.lastPathComponent == "module.json" && u.deletingLastPathComponent().lastPathComponent != "chain" { n += 1 }
        return n
    }()
}

/// what this Pung brings, said once after an update (in the player's words; the release note's first lines)
enum WhatsNew {
    static let of = "0.22" // the Pung these lines are about: a release asks (scripts/release-check.py)
    static let lines: [(String, String)] = [
        ("The keys are an instrument", "Pull them to any height. Scales, chords that hold, bend and mod, and they feel how hard you strike."),
        ("Undo", "Two arrows in the Rack and on every instrument take back what you did, one step at a time."),
        ("Your fingers count", "Slide and pressure on a key are heard with every sound, each finger by itself where the instrument can."),
        ("A channel for each chain", "A chain set to a MIDI channel hears that one alone. And Panic, in the bar, silences everything."),
    ]
}

struct LaunchRide: View {
    let moment: LaunchMoment
    let store: RackStore
    var done: () -> Void

    @State private var began: Date?
    @State private var rideOver = false
    @State private var leaving = false
    @Environment(\.accessibilityReduceMotion) private var still

    private var ready: Bool { store.ready && !store.modules.isEmpty }
    private var count: Int { max(PungVersion.instruments, store.modules.count) }

    var body: some View {
        GeometryReader { g in
            let wide = g.size.width > g.size.height
            let logoW = min(760, g.size.width * (wide ? 0.56 : 0.78))
            ZStack {
                RackLook.ground.ignoresSafeArea()
                VStack(spacing: 0) {
                    Spacer(minLength: 0)
                    VStack(alignment: .leading, spacing: logoW * 0.035) {
                        PungRideLogo(began: began).frame(width: logoW)
                        tagline(width: logoW)
                    }
                    if case .update = moment { news.frame(maxWidth: min(560, g.size.width - 48)).padding(.top, 44) }
                    Spacer(minLength: 0)
                }
                .frame(maxWidth: .infinity)
                VStack {
                    Spacer()
                    HStack(alignment: .firstTextBaseline) {
                        status
                        Spacer(minLength: 16)
                        Text("PUNG \(PungVersion.short)").font(.caption.monospaced().weight(.medium)).foregroundStyle(RackLook.muted)
                            .accessibilityHidden(true)
                    }
                    .padding(.horizontal, 32).padding(.bottom, 11)
                }
            }
        }
        .contentShape(Rectangle())
        .onTapGesture { if ready { leave() } }   // (a press ends it once the Rack is ready; nothing needs one)
        .opacity(leaving ? 0 : 1)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("launch.ride")
        .task {
            began = Date()
            try? await Task.sleep(for: .seconds(still ? 0.6 : PungRide.shared.duration))
            if Task.isCancelled { return }
            rideOver = true
            maybeLeave()
            // (a Rack that never gets ready keeps its own waiting screen: this one never stands between the player and it)
            try? await Task.sleep(for: .seconds(20))
            if !Task.isCancelled { leave() }
        }
        .onChange(of: ready) { _, _ in maybeLeave() }
        .onAppear { UIAccessibility.post(notification: .announcement, argument: "Pung. \(words)") }
    }

    /// the words under the logo, on one line exactly as wide as it (the brand's lockup: site/pung.css, .lockup): from the
    /// P's stem to the G's edge, whatever the logo's size, so the space between the letters is what is left. Lettering of
    /// the logo, drawn as it is, and said as one
    private func tagline(width: CGFloat) -> some View {
        let size = width * 0.0345
        return Canvas { ctx, box in
            let letters = "OPEN · INSTRUMENT · NETWORK".map { c in
                ctx.resolve(Text(String(c)).font(.system(size: size, weight: .semibold).width(.expanded))
                    .foregroundStyle(c == "·" ? PungInk.dot : RackLook.muted))
            }
            let wide = letters.map { $0.measure(in: CGSize(width: 1000, height: 1000)).width }
            let bear = size * 0.055   // (the room a letter has at its sides: the O and the K stand on the logo's edges)
            let gap = (box.width + 2 * bear - wide.reduce(0, +)) / CGFloat(letters.count - 1)
            var x = -bear
            for (l, w) in zip(letters, wide) {
                ctx.draw(l, at: CGPoint(x: x, y: box.height / 2), anchor: .leading)
                x += w + gap
            }
        }
        .frame(width: width, height: size * 1.4)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Open Instrument Network")
        .accessibilityAddTraits(.isStaticText)
    }

    private var news: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("NEW IN THIS PUNG").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.soundInk)
            ForEach(WhatsNew.lines, id: \.0) { l in
                VStack(alignment: .leading, spacing: 3) {
                    Text(l.0).font(.headline).fixedSize(horizontal: false, vertical: true)
                    Text(l.1).font(.subheadline).foregroundStyle(RackLook.soft).fixedSize(horizontal: false, vertical: true)
                }
                .accessibilityElement(children: .combine)
            }
        }
        .padding(22)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RackLook.panel, in: RoundedRectangle(cornerRadius: 16))
        .overlay(RoundedRectangle(cornerRadius: 16).strokeBorder(RackLook.line))
        .opacity(began == nil ? 0 : 1)
        .animation(.easeOut(duration: 0.6).delay(still ? 0 : 0.8), value: began)
        .accessibilityIdentifier("launch.news")
    }

    private var words: String {
        if ready && rideOver {
            if case .update = moment { return "Updated to Pung \(PungVersion.short) · opening your Rack" }
            return "Ready · opening your Rack"
        }
        return count > 0 ? "Waking \(count) instruments" : "Waking the instruments"
    }

    private var status: some View {
        HStack(spacing: 10) {
            if !(ready && rideOver) { PungWait(size: 18) } else { PungMark(size: 18) }
            Text(words.uppercased()).font(.caption.monospaced().weight(.semibold)).tracking(1.2)
                .foregroundStyle(ready && rideOver ? RackLook.fg : RackLook.soft)
                .contentTransition(.opacity)
        }
        .animation(.easeInOut(duration: 0.25), value: words)
        .frame(minHeight: 44).contentShape(Rectangle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(words)
        .accessibilityAddTraits(.isStaticText)   // (said, not pressed: a press anywhere goes on)
        .accessibilityIdentifier("launch.status")
    }

    private func maybeLeave() {
        guard rideOver, ready, !leaving else { return }
        Task {
            // ("Ready · opening your Rack" is read, then it goes; after an update the news stays long enough to be read)
            var stay = still ? 0.3 : 0.9
            if case .update = moment { stay = 2.6 }
            // (a UI test looks at the notice while it stands, not while it goes: ios/rack-uitests, testAnUpdateSaysWhatIsNew)
            if ProcessInfo.processInfo.arguments.contains("-pung-ride-hold") { stay = 12 }
            try? await Task.sleep(for: .seconds(stay))
            leave()
        }
    }

    private func leave() {
        guard !leaving else { return }
        withAnimation(.easeOut(duration: still ? 0.15 : 0.45)) { leaving = true }
        Task {
            try? await Task.sleep(for: .seconds(0.5))
            done()
        }
    }
}
