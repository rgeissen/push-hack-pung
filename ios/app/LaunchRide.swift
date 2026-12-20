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
    static let lines: [(String, String)] = [
        ("Save a rack as a stack", "⌘S, or Save in the Rack's bar. It goes to your other Pungs and opens in GarageBand, AUM and your Mac's Rack."),
        ("Keys under the Rack", "Play the chosen chain from the screen, with every finger; the octave is kept."),
        ("Your network, everywhere", "Switch the network or keeping in step on one Pung, and every Pung of yours follows."),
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
                    .padding(.horizontal, 32).padding(.bottom, 24)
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

    private func tagline(width: CGFloat) -> some View {
        HStack(spacing: 0) {
            Text("OPEN")
            Text(" · ").foregroundStyle(PungInk.dot)
            Text("INSTRUMENT")
            Text(" · ").foregroundStyle(PungInk.dot)
            Text("NETWORK")
        }
        .font(.system(size: max(13, width * 0.026), weight: .semibold).width(.expanded))
        .tracking(max(13, width * 0.026) * 0.34)
        .foregroundStyle(RackLook.muted)
        .lineLimit(1).minimumScaleFactor(0.6)
        .padding(.leading, width * 0.004)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Open Instrument Network")
    }

    private var news: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("NEW IN THIS PUNG").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.soundInk)
            ForEach(WhatsNew.lines, id: \.0) { l in
                VStack(alignment: .leading, spacing: 3) {
                    Text(l.0).font(.headline)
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
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(words)
        .accessibilityIdentifier("launch.status")
    }

    private func maybeLeave() {
        guard rideOver, ready, !leaving else { return }
        Task {
            // ("Ready · opening your Rack" is read, then it goes; after an update the news stays long enough to be read)
            var stay = still ? 0.3 : 0.9
            if case .update = moment { stay = 2.6 }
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
