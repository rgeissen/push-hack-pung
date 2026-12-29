// The Pung Rack's native face on an iPad (docs/PUNG-IOS.md, "The design", 3; the owner chose Split, 2026-12-20): what it
// shows comes from Pung in this process (pung://, PungScheme.call), the same calls the Rack's page makes (src/rackweb.go,
// src/rackstack.go): the rack as it stands, what moves (levels, keys held, load) ten times a second, the instruments that
// may stand in a chain. Nothing about an instrument is decided here: its panel, its sounds and its modulation are Pung's
// own drawing (PanelView), as on every other hardware.
import Foundation
import Observation

struct RackDevice: Decodable, Identifiable, Hashable {
    let id: Int
    let n: Int            // the device number the rest of Pung's API knows it by (-1: not made yet)
    let module: String
    let kind: String      // midi_fx | instrument | audio_fx
    let name: String
    let bypass: Bool
    let sound: String?
}

struct RackChain: Decodable, Identifiable, Hashable {
    let id: Int
    let name: String
    let devices: [RackDevice]
    let source: Int
    let channel: Int      // -1: any
    let keyLo: Int
    let keyHi: Int
    let velLo: Int
    let velHi: Int
    let transpose: Int
    let gainDb: Double
    let pan: Double
    let mute: Bool
    let solo: Bool
    let limiter: Bool?

    var instrument: RackDevice? { devices.first { $0.kind == "instrument" } }
    /// the device whose strip shows: the one chosen, else the instrument, else the first
    func device(_ shown: Int?) -> RackDevice? { devices.first { $0.id == shown } ?? instrument ?? devices.first }
}

struct RackLoad: Decodable, Hashable {
    let share: Double
    let voices: Int?
}

struct RackDoc: Decodable {
    let possible: Bool?
    let on: Bool?
    let name: String?
    let tempo: Double?
    let chains: [RackChain]?
    let master: RackChain?
    let load: RackLoad?
    let error: String?
    let undo: String?   // what a step back in the rack itself would take back, and forward (src/rackundo.go)
    let redo: String?
}

struct RackMoving: Decodable {
    struct Chain: Decodable { let id: Int; let meter: Double; let notes: Int; let held: [Int]? }
    /// a key struck into the rack, whatever the zones (src/rack.go, playedKey): a zone is set by playing (RackKeys)
    struct Played: Decodable, Hashable { let n: UInt64; let key: Int }
    let gen: UInt64?
    let chains: [Chain]?
    let master: Double?
    let load: RackLoad?
    let played: [Played]?
}

struct RackModule: Decodable, Identifiable, Hashable {
    let module: String
    let name: String
    let kind: String
    let tags: String?
    let maker: String?          // who made it, in a line, for one whose credits nobody knows
    let credits: [RackCredit]?  // who did what for it (Credits.swift)
    let creditNote: String?
    let version: String?
    let license: String?
    let page: Bool?             // pung.live has a page of it, with its licence and its source code
    var id: String { module + "/" + kind }
}

/// the three kinds, in the words a player reads (CLAUDE.md, "Words": Sound, Audio FX, MIDI FX)
enum RackKind: String, CaseIterable, Identifiable {
    case midi = "midi_fx", sound = "instrument", audio = "audio_fx"
    var id: String { rawValue }
    var title: String { switch self { case .midi: "MIDI FX"; case .sound: "Sound"; case .audio: "Audio FX" } }
}

@MainActor @Observable
final class RackStore {
    /// "/api/rack" (the app's own rack) or "/api/racks/<n>" (a plugin instance's)
    let base: String
    private(set) var doc: RackDoc?
    private(set) var levels = [Int: Double]()       // chain id -> its meter now (0..1)
    private(set) var held = [Int: Int]()            // chain id -> keys held now
    private(set) var heldKeys = [Int: [Int]]()      // chain id -> which keys it holds now (the units' note dots, Keys)
    private(set) var struck = [RackMoving.Played]() // the keys struck lately, whatever the zones, oldest first
    private(set) var masterLevel = 0.0
    private(set) var load = 0.0
    private(set) var modules = [RackModule]()
    func module(_ id: String) -> RackModule? { modules.first { $0.module == id } }
    /// the chain shown on the right
    var selection: Int?
    /// what Pung refused last, said where the player looks (cleared by the next thing that works)
    var problem: String?
    /// a long change under way ("Adding Braids"): said while it runs, and the controls that would queue behind it wait
    private(set) var doing: String?
    private var gen: UInt64 = .max
    private var loop: Task<Void, Never>?

    init(base: String) { self.base = base }

    var chains: [RackChain] { doc?.chains ?? [] }
    var ready: Bool { doc != nil }
    func chain(_ id: Int?) -> RackChain? { chains.first { $0.id == id } }

    /// starts reading (while shown) and stops when the view goes
    func start() {
        guard loop == nil else { return }
        loop = Task { [weak self] in
            while !Task.isCancelled {
                guard let self else { return }
                await self.tick()
                try? await Task.sleep(for: .milliseconds(self.doc == nil ? 400 : 100))
            }
        }
    }

    func stop() { loop?.cancel(); loop = nil }

    // ---- reading ----------------------------------------------------------------------------------------------

    private func tick() async {
        guard let m: RackMoving = await Self.get(base + "/moving") else { return }
        var lv = [Int: Double](), hd = [Int: Int](), hk = [Int: [Int]]()
        for c in m.chains ?? [] { lv[c.id] = c.meter; hd[c.id] = c.held?.count ?? 0; hk[c.id] = c.held ?? [] }
        // (each set only when it changed: a view that reads it is drawn again only then)
        if lv != levels { levels = lv }
        if hd != held { held = hd }
        if hk != heldKeys { heldKeys = hk }
        let st = m.played ?? []
        if st != struck { struck = st }
        if (m.master ?? 0) != masterLevel { masterLevel = m.master ?? 0 }
        if (m.load?.share ?? 0) != load { load = m.load?.share ?? 0 }
        if let g = m.gen, g != gen || doc == nil {
            gen = g
            await refresh()
        }
        if modules.isEmpty, doc != nil {
            struct List: Decodable { let modules: [RackModule]? }
            if let l: List = await Self.get(base + "/modules") { modules = l.modules ?? [] }
        }
    }

    func refresh() async {
        guard let d: RackDoc = await Self.get(base) else { return }
        doc = d
        if chain(selection) == nil { selection = chains.first?.id }
    }

    // ---- changing ---------------------------------------------------------------------------------------------

    /// one change of the rack: said while it runs if it is a long one, its refusal said after, the rack read again
    @discardableResult
    private func change(_ say: String?, _ method: String, _ path: String, _ body: [String: Any] = [:], at: String? = nil) async -> [String: Any]? {
        if let say {
            if doing != nil { return nil }   // (one long change at a time: a second would queue behind it)
            doing = say
        }
        defer { if say != nil { doing = nil } }
        let (code, reply) = await Self.send(method, (at ?? base) + path, body)
        if code != 200 {
            problem = (reply["error"] as? String) ?? (code == 0 ? "Pung is still starting." : "That did not work (\(code)).")
            return nil
        }
        problem = nil
        await refresh()
        return reply
    }

    func set(_ chain: Int, _ fields: [String: Any]) async {
        var f = fields
        if sliding == chain, f["gain_db"] != nil || f["pan"] != nil { f["drag"] = drag }   // (the end of the move the finger made)
        slid = nil
        while posting { try? await Task.sleep(for: .milliseconds(4)) }   // (what is still on its way must not come after the last word)
        sliding = nil
        await change(nil, "POST", "/chains/\(chain)", f)
    }

    /// a level or a pan under the finger (0: the master's): what it says now goes to Pung at once and the newest only, thirty times a
    /// second at most; the rack is not read again until the finger is up (set), and what is read meanwhile does not move the
    /// slider it is on
    func slide(_ chain: Int, _ field: String, _ v: Double) {
        if sliding != chain { drag = Int.random(in: 1...0x3fff_ffff) }
        sliding = chain
        slid = (chain, field, v)
        if sending { return }
        sending = true
        let base = base
        Task { [weak self] in
            while let self, let (c, f, v) = self.slid {
                self.slid = nil
                self.posting = true
                _ = await Self.send("POST", base + "/chains/\(c)", [f: v, "drag": self.drag])
                self.posting = false
                try? await Task.sleep(for: .milliseconds(33))
            }
            self?.sending = false
        }
    }
    /// the chain whose slider a finger is on
    @ObservationIgnored private(set) var sliding: Int?
    @ObservationIgnored private var slid: (Int, String, Double)?
    @ObservationIgnored private var sending = false
    @ObservationIgnored private var posting = false
    /// one move of the finger is one step of undo, however long it rests on the way: its number (rackundo.go)
    @ObservationIgnored private var drag = 0
    func setMaster(_ fields: [String: Any]) async { await set(0, fields) }

    /// a chain just made with its Sound, for the Rack to go into it (its panel is what the player chose it for)
    var arrived: Int?

    /// the device to show when a chain opens next (a device pressed in the overview: its own panel, not the Sound's);
    /// taken once by the chain's view
    var wanted: Int?
    func takeWanted() -> Int? { defer { wanted = nil }; return wanted }

    /// a new chain, with an instrument when one is given; it is shown at once
    func newChain(_ module: RackModule? = nil) async {
        let before = Set(chains.map(\.id))
        await change(module.map { "Adding \($0.name)" } ?? "Adding a chain", "POST", "/chains", ["module": module?.module ?? ""])
        if let new = chains.first(where: { !before.contains($0.id) }) {
            selection = new.id
            if module != nil { arrived = new.id }
        }
    }

    func add(_ module: RackModule, to chain: Int) async {
        await change("Adding \(module.name)", "POST", "/chains/\(chain)/devices", ["module": module.module, "kind": module.kind])
    }

    /// silence: every note off on every chain, those the keyboards keep and those a MIDI effect gave too
    func panic() async {
        guard await change(nil, "POST", "/panic", [:]) != nil else { return }
        say("Every note off.")
    }

    /// one step back in the rack itself, or forward; last: the last thing done, a device's sound too (a keyboard's Command Z)
    func step(forward: Bool = false, last: Bool = false) async {
        guard let reply = await change(nil, "POST", "/undo", ["redo": forward, "last": last]) else { return }
        if let took = reply["took"] as? String, !took.isEmpty { told = (forward ? "Done again: " : "Taken back: ") + took }
        if let id = selection, chain(id) == nil { selection = chains.first?.id }
    }

    func remove(_ device: RackDevice) async { await change("Removing \(device.name)", "DELETE", "/devices/\(device.id)") }
    func bypass(_ device: RackDevice, _ on: Bool) async { await change(nil, "POST", "/devices/\(device.id)", ["bypass": on]) }
    func move(_ device: RackDevice, to: Int) async { await change(nil, "POST", "/devices/\(device.id)", ["to": to]) }
    func move(chain: Int, to: Int) async { await change(nil, "POST", "/chains/\(chain)", ["to": to]) }
    func delete(chain: Int) async { await change("Removing the chain", "DELETE", "/chains/\(chain)") }

    /// a second of a chain, right after it, sounding as it does; it is shown at once
    func duplicate(chain: Int) async {
        let name = self.chain(chain)?.name ?? "the chain"
        if let reply = await change("Duplicating \(name)", "POST", "/chains/\(chain)/duplicate"), let id = reply["id"] as? Int {
            selection = id
        }
    }

    // ---- keeping the rack (the owner, 2026-12-20: "can you save a rack configuration as a stack?") --------------
    // The rack as it stands, kept as the stack it is (src/rackstack.go, saveAs: pung_stack 2, host "rack") in the one
    // library the app and every plugin instance share; from there it is the player's other Pungs' within seconds (the
    // peer tier's own racks), every instance offers it among its presets, and a Mac's Rack opens it as it opens its own.

    /// a short word that something worked, said where the player looks (RackNotice), gone after a few seconds
    var told: String?

    /// the names of the racks kept here (their file names, which is what saving under a name writes)
    func keptNames() async -> [String] {
        struct Saved: Decodable { struct Row: Decodable { let file: String }; let saved: [Row]? }
        let s: Saved? = await Self.get(base + "/saved")
        return (s?.saved ?? []).map(\.file)
    }

    /// what saving under this name writes (src/rackstack.go, rackFileName): the replace question asks about that file
    nonisolated static func fileName(_ name: String) -> String {
        var out = ""
        for ch in name.trimmingCharacters(in: .whitespacesAndNewlines) {
            if ch.isLetter || ch.isNumber || " -_()'&.".contains(ch) { out.append(ch) } else { out.append("-") }
        }
        out = out.trimmingCharacters(in: CharacterSet(charactersIn: " .-"))
        if out.count > 80 { out = String(out.prefix(80)).trimmingCharacters(in: .whitespaces) }
        return out
    }

    /// the rack kept under a name; the rack takes that name. Answers the name it was kept under, nil when refused.
    @discardableResult
    func keep(as name: String) async -> String? {
        guard let reply = await change("Saving the rack", "POST", "/saved", ["name": name]) else { return nil }
        let kept = (reply["name"] as? String) ?? name
        // where it goes from here, as it is: the app carries the library to the player's other Pungs; inside a host the
        // plugin never touches the network and it goes with the app's next round (SyncMark says the same)
        let inAccount = Self.inAccount()
        say(!inAccount ? "“\(kept)” is saved"
            : base == "/api/rack" ? "“\(kept)” is saved, here and on your other Pungs"
            : "“\(kept)” is saved; the Pung app takes it to your other Pungs")
        return kept
    }

    // ---- an instrument's sound kept, in one press (src/quicksave.go): Pung names it; its name and the way back come after

    /// the last save, while something can be done about it
    var saved: SavedSound?
    @ObservationIgnored private var saving = false

    /// Save; again: a copy, though nothing changed. True when it is done.
    @discardableResult
    func saveSound(_ n: Int, again: Bool = false) async -> Bool { await sound(n, "quicksave", ["again": again]) }
    /// the save taken back; both: what was saved over is as it was, and this sound stands beside it
    @discardableResult
    func unsave(_ n: Int, both: Bool = false) async -> Bool { await sound(n, "unsave", ["both": both]) }
    private func sound(_ n: Int, _ what: String, _ body: [String: Any]) async -> Bool {
        guard !saving else { return false }   // (a double tap is one save)
        saving = true
        defer { saving = false }
        guard let r = await change(nil, "POST", "/\(n)/sounds/\(what)", body, at: "/api/devices") else { return false }
        saved = SavedSound(n: n, name: r["name"] as? String ?? "", how: r["how"] as? String ?? "", says: r["says"] as? String ?? "",
                           next: (r["next"] as? [[String: String]] ?? []).map { .init(does: $0["do"] ?? "", says: $0["says"] ?? "") })
        return true
    }
    @discardableResult
    func renameSound(_ n: Int, _ name: String, to: String) async -> Bool { await sound(n, "rename", ["name": name, "to": to]) }

    /// whether this iPad is in a player's account (what the app's sync monitor last wrote into the App Group)
    nonisolated static func inAccount() -> Bool {
        struct Doc: Decodable { let registered: Bool }
        let url = PungEngine.group.appendingPathComponent("Pung/sync.json")
        guard let d = try? Data(contentsOf: url), let doc = try? JSONDecoder().decode(Doc.self, from: d) else { return false }
        return doc.registered
    }

    func say(_ s: String) {
        told = s
        Task { [weak self] in
            try? await Task.sleep(for: .seconds(4))
            if self?.told == s { self?.told = nil }
        }
    }

    // ---- the calls, off the main thread ------------------------------------------------------------------------

    nonisolated private static func get<T: Decodable>(_ path: String) async -> T? {
        await Task.detached(priority: .userInitiated) {
            let (code, body) = PungScheme.call("GET", path)
            guard code == 200 else { return nil }
            let d = JSONDecoder()
            d.keyDecodingStrategy = .convertFromSnakeCase
            return try? d.decode(T.self, from: body)
        }.value
    }

    nonisolated private static func send(_ method: String, _ path: String, _ body: [String: Any]) async -> (Int, [String: Any]) {
        let data = (try? JSONSerialization.data(withJSONObject: body)) ?? Data("{}".utf8)
        return await Task.detached(priority: .userInitiated) {
            let (code, reply) = PungScheme.call(method, path, data)
            return (code, ((try? JSONSerialization.jsonObject(with: reply)) as? [String: Any]) ?? [:])
        }.value
    }
}

/// what a press on Save did (src/quicksave.go), in Pung's own words, and the buttons that follow, as Pung says them:
/// rename, copy, both or undo
struct SavedSound: Identifiable, Equatable {
    let id = UUID()
    let n: Int
    let name: String, how: String, says: String
    let next: [Next]
    struct Next: Equatable { let does: String, says: String }
}

// ---- how the rack's facts read --------------------------------------------------------------------------------

enum RackText {
    static let noteNames = ["C", "C♯", "D", "D♯", "E", "F", "F♯", "G", "G♯", "A", "A♯", "B"]
    /// a key as a player names it (C3 is 60, as Ableton has it)
    static func note(_ n: Int) -> String { noteNames[((n % 12) + 12) % 12] + String(n / 12 - 2) }

    static func zone(_ c: RackChain) -> String {
        let ch = c.channel < 0 ? "Any channel" : "Ch \(c.channel + 1)"
        let keys = (c.keyLo == 0 && c.keyHi == 127) ? "all keys" : "\(note(c.keyLo))–\(note(c.keyHi))"
        return "\(ch) · \(keys)"
    }

    static func db(_ v: Double) -> String { v <= -60 ? "−∞ dB" : String(format: "%@%.1f dB", v < 0 ? "−" : "", abs(v)).replacingOccurrences(of: ".0 dB", with: " dB") }
    static func pan(_ v: Double) -> String { abs(v) < 0.01 ? "C" : (v < 0 ? "L" : "R") + "\(Int((abs(v) * 50).rounded()))" }

    /// what VoiceOver says of a chain
    static func spoken(_ c: RackChain) -> String {
        var s = "\(c.name), \(zone(c)), level \(db(c.gainDb))"
        if let i = c.instrument { s += ", \(i.name)" }
        if c.mute { s += ", muted" }
        if c.solo { s += ", solo" }
        return s
    }
}
