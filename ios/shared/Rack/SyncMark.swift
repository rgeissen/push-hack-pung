// How Pung Sync stands, in the Rack's toolbar (docs/PUNG-IOS.md, 5a): the app's monitor writes it into the App Group
// (<group>/Pung/sync.json) as it reads Pung's peer tier; the plugin, which never touches the network, reads the same
// file, so the Rack inside a host says how the player's library stands too ("In step, 2 min ago", by the app).
import SwiftUI

@MainActor
final class SyncFacts: ObservableObject {
    struct Peer: Decodable, Equatable { let name: String; let state: String }
    struct Doc: Decodable { let registered: Bool; let on: Bool; let summary: String; let peers: [Peer]; let at: String }
    @Published private(set) var doc: Doc?
    @Published private(set) var at: Date?
    private var timer: Timer?

    func start() {
        read()
        timer?.invalidate()
        timer = Timer.scheduledTimer(withTimeInterval: 5, repeats: true) { [weak self] _ in Task { @MainActor in self?.read() } }
    }
    func stop() { timer?.invalidate(); timer = nil }

    private func read() {
        let url = PungEngine.group.appendingPathComponent("Pung/sync.json")
        guard let d = try? Data(contentsOf: url), let doc = try? JSONDecoder().decode(Doc.self, from: d) else { doc = nil; return }
        self.doc = doc
        at = ISO8601DateFormatter().date(from: doc.at)
    }

    var symbol: String {
        guard let d = doc, d.registered, d.on else { return "icloud.slash" }
        if d.summary == "Bringing in" { return "arrow.triangle.2.circlepath" }
        return d.summary == "In step" || d.summary == "In your account" ? "checkmark.icloud" : "exclamationmark.icloud"
    }

    /// what the mark says, with when the app last looked (the plugin's view of it may be older)
    var words: String {
        guard let d = doc else { return "Not in step" }
        guard d.registered else { return "Not in step" }
        guard let at else { return d.summary }
        let s = -at.timeIntervalSinceNow
        let when = s < 90 ? "now" : s < 3600 ? "\(Int(s / 60)) min ago" : s < 86400 ? "\(Int(s / 3600)) h ago" : "\(Int(s / 86400)) d ago"
        return "\(d.summary), \(when)"
    }
}

/// the mark: a symbol and its words; in the app a press opens Setup's Sharing, in the plugin it says who keeps it
struct SyncMark: View {
    @StateObject private var facts = SyncFacts()
    var open: (() -> Void)?
    /// the symbol alone (the folded list of chains); its words are read out all the same
    var small = false
    @State private var told = false

    var body: some View {
        Button {
            if let open { open() } else { told = true }
        } label: {
            // (never cut: "1 of 2 in step, 13 min ago" takes a second line in the Chain's narrow list, build 12's audit;
            // a Label there kept to one line whatever it was told, so the symbol and the words stand side by side)
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Image(systemName: facts.symbol)
                if !small { Text(facts.words).multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true) }
            }
            .font(.subheadline)
            .frame(minWidth: 44, minHeight: 44, alignment: small ? .center : .leading).contentShape(Rectangle())   // (a finger's target, not the words')
        }
        .accessibilityLabel("Pung Sync: \(facts.words)")
        .accessibilityHint(open == nil ? "Says how this library is kept in step" : "Opens Setup's sharing")
        .popover(isPresented: $told) {
            Text(facts.doc?.registered == true
                 ? "Your presets, stacks, racks and instrument files are in step between your own Pungs. What you save here goes to them when the Pung app runs."
                 : "Sign in with pung.live in the Pung app (Setup) and this Pung joins your others.")
                .font(.callout).padding(20).frame(width: 340)
        }
        .onAppear { facts.start() }
        .onDisappear { facts.stop() }
    }
}
