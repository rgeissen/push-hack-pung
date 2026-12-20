// Live on an iPad (the owner, 2026-12-20: "on the standalone app we could see a live tab (if used in a host) - in a
// host we don't"): Live is the first section on every Pung and says what is live there; on an iPad that is each Pung
// Rack open in a host (GarageBand, AUM, ...). Each instance of the plugin runs in its host's extension process, where the
// app cannot ask it anything, so it says so itself: a small note in the App Group the app and the plugin share
// (<group>/Live/<instance>.json), written every two seconds while the instance lives and taken away when it closes. A
// note not written for ten seconds is a host that ended without a word (or that iOS paused): the app no longer shows it,
// and takes it away after a minute. The app's own Rack is under Rack, not here. Inside a host there are no sections.
import Foundation

struct LiveNote: Codable, Identifiable, Equatable {
    struct Chain: Codable, Equatable, Hashable {
        let name: String
        let sound: String?
        let meter: Double
        let mute: Bool
    }
    let id: String
    let name: String
    let since: Date
    let updated: Date
    let chains: [Chain]
}

enum LiveNotes {
    static var folder: URL { PungEngine.group.appendingPathComponent("Live", isDirectory: true) }
    /// a note older than this is not shown (its host ended, or iOS paused it)
    static let fresh: TimeInterval = 10

    private static let coder: (JSONEncoder, JSONDecoder) = {
        let e = JSONEncoder(), d = JSONDecoder()
        e.dateEncodingStrategy = .iso8601; d.dateDecodingStrategy = .iso8601
        return (e, d)
    }()

    static func write(_ n: LiveNote) {
        try? FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        guard let d = try? coder.0.encode(n) else { return }
        try? d.write(to: folder.appendingPathComponent(n.id + ".json"), options: .atomic)
    }

    static func remove(_ id: String) { try? FileManager.default.removeItem(at: folder.appendingPathComponent(id + ".json")) }

    /// the notes of the racks open now, the earliest opened first; a note left a minute ago by a host that ended is removed
    static func read(now: Date = Date()) -> [LiveNote] {
        let files = (try? FileManager.default.contentsOfDirectory(at: folder, includingPropertiesForKeys: nil)) ?? []
        var out: [LiveNote] = []
        for f in files where f.pathExtension == "json" {
            guard let d = try? Data(contentsOf: f), let n = try? coder.1.decode(LiveNote.self, from: d) else { continue }
            let age = now.timeIntervalSince(n.updated)
            if age > 60 { try? FileManager.default.removeItem(at: f); continue }
            if age <= fresh { out.append(n) }
        }
        return out.sorted { $0.since < $1.since }
    }
}

/// an instance's note, kept while it lives (the plugin, PungRackAudioUnit): what its rack holds and how loud each chain is
final class LivePresence {
    private let id = UUID().uuidString
    private let since = Date()
    private let rack: Int32
    private var timer: DispatchSourceTimer?

    init(rack: Int32) {
        self.rack = rack
        let t = DispatchSource.makeTimerSource(queue: .global(qos: .utility))
        t.schedule(deadline: .now(), repeating: 2)
        t.setEventHandler { [weak self] in self?.write() }
        t.resume()
        timer = t
    }

    func stop() {
        timer?.cancel(); timer = nil
        LiveNotes.remove(id)
    }

    deinit { stop() }

    private func write() {
        let d = JSONDecoder(); d.keyDecodingStrategy = .convertFromSnakeCase
        let (code, body) = PungScheme.call("GET", "/api/racks/\(rack)")
        guard code == 200, let doc = try? d.decode(RackDoc.self, from: body) else { return }
        var meters: [Int: Double] = [:]
        let (mc, mb) = PungScheme.call("GET", "/api/racks/\(rack)/moving")
        if mc == 200, let m = try? d.decode(RackMoving.self, from: mb) { for c in m.chains ?? [] { meters[c.id] = c.meter } }
        let chains = (doc.chains ?? []).map {
            LiveNote.Chain(name: $0.name, sound: $0.instrument?.name, meter: meters[$0.id] ?? 0, mute: $0.mute)
        }
        let name = doc.name.flatMap { $0.isEmpty ? nil : $0 } ?? "Pung Rack"
        LiveNotes.write(LiveNote(id: id, name: name, since: since, updated: Date(), chains: chains))
    }
}
