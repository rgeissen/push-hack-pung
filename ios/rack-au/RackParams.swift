// What a host can automate of a Pung Rack instance (src/rackparams.go; docs/PUNG-IOS.md, "The design", 1): the
// AUParameterTree. Its addresses stand for good (the master's volume; per chain place its volume, pan, mute and its
// instrument's first eight controls), so a host's automation lands on the same thing in a project opened again; only
// the names follow what the rack holds ("Bass Cutoff"), and the tree is given anew when they change.
//
// Three ways a value moves, none of them on the host's realtime thread into Go:
//   * the host sets one (its knob, its automation read outside the render): implementorValueObserver, queued;
//   * the host's automation comes with a block (parameter events): RackRender.m keeps them, this thread takes them;
//   * the player turns a control in Pung (the window, an iPad's keyboard): read back every tenth of a second and told
//     to the host, so its lanes and knobs show what plays.
import AudioToolbox
import Foundation

final class RackParams {
    struct Spec: Decodable {
        let a: Int
        let n: String
        let k: String      // db | pan | bool | norm
        let min: Double
        let max: Double
        let v: Double
        let t: String?     // the value as the instrument says it (norm)
    }
    static let chains = 16, controls = 8

    private(set) var tree: AUParameterTree
    /// a new tree (its names changed): the Audio Unit hands it to its host
    var treeChanged: ((AUParameterTree) -> Void)?

    private let lock = NSLock()
    private var values = [AUParameterAddress: AUValue]()
    private var kinds = [AUParameterAddress: String]()
    private var texts = [AUParameterAddress: (AUValue, String)]()
    private var names = [Int: String]()
    private var rack: Int32 = 0
    private let queue = DispatchQueue(label: "live.pung.rack.params", qos: .userInitiated)
    private var timer: DispatchSourceTimer?
    private var tick = 0

    init() {
        tree = AUParameterTree.createTree(withChildren: [])
        tree = make(Self.placeholder())
    }

    deinit { timer?.cancel() }

    /// the tree before the rack is there: every address, named for its place (as rackparams.go names an empty place)
    static func placeholder() -> [Spec] {
        var s = [Spec(a: 0, n: "Master Volume", k: "db", min: -60, max: 12, v: 0, t: nil)]
        for c in 1...chains {
            s += [Spec(a: c * 100, n: "Chain \(c) Volume", k: "db", min: -60, max: 12, v: 0, t: nil),
                  Spec(a: c * 100 + 1, n: "Chain \(c) Pan", k: "pan", min: -1, max: 1, v: 0, t: nil),
                  Spec(a: c * 100 + 2, n: "Chain \(c) Mute", k: "bool", min: 0, max: 1, v: 0, t: nil)]
            for k in 0..<controls { s.append(Spec(a: c * 100 + 10 + k, n: "Chain \(c) Control \(k + 1)", k: "norm", min: 0, max: 1, v: 0, t: nil)) }
        }
        return s
    }

    private func make(_ specs: [Spec]) -> AUParameterTree {
        var groups = [AUParameterNode]()
        var byChain = [Int: [AUParameter]]()
        lock.lock()
        for s in specs {
            let unit: AudioUnitParameterUnit = s.k == "db" ? .decibels : s.k == "pan" ? .pan : s.k == "bool" ? .boolean : .generic
            var flags: AudioUnitParameterOptions = [.flag_IsReadable, .flag_IsWritable]
            if s.k != "bool" { flags.insert(.flag_CanRamp) }
            let addr = AUParameterAddress(s.a)
            let p = AUParameterTree.createParameter(withIdentifier: "p\(s.a)", name: s.n, address: addr, min: AUValue(s.min),
                                                    max: AUValue(s.max), unit: unit, unitName: nil, flags: flags,
                                                    valueStrings: nil, dependentParameters: nil)
            p.value = AUValue(s.v)   // (Pung's value: what plays)
            values[addr] = p.value
            kinds[addr] = s.k
            if let t = s.t { texts[addr] = (AUValue(s.v), t) }
            names[s.a] = s.n
            byChain[s.a / 100, default: []].append(p)
        }
        lock.unlock()
        for c in byChain.keys.sorted() {
            let ps = byChain[c]!
            if c == 0 { groups += ps as [AUParameterNode]; continue }
            let label = ps.first.map { String($0.displayName.dropLast(" Volume".count)) } ?? "Chain \(c)"
            groups.append(AUParameterTree.createGroup(withIdentifier: "chain\(c)", name: label, children: ps))
        }
        let t = AUParameterTree.createTree(withChildren: groups)
        t.implementorValueObserver = { [weak self] p, v in self?.hostSet(p.address, v) }
        t.implementorValueProvider = { [weak self] p in self?.value(p.address) ?? p.value }
        t.implementorStringFromValueCallback = { [weak self] p, v in self?.text(p.address, v?.pointee ?? p.value) ?? "" }
        return t
    }

    private func value(_ a: AUParameterAddress) -> AUValue? {
        lock.lock(); defer { lock.unlock() }
        return values[a]
    }

    private func text(_ a: AUParameterAddress, _ v: AUValue) -> String {
        lock.lock(); let k = kinds[a] ?? "norm", t = texts[a]; lock.unlock()
        switch k {
        case "db": return v <= -60 ? "-inf dB" : String(format: "%.1f dB", v)
        case "pan": return abs(v) < 0.005 ? "C" : String(format: "%@%d", v < 0 ? "L" : "R", Int((abs(v) * 50).rounded()))
        case "bool": return v >= 0.5 ? "On" : "Off"
        default:
            if let t, abs(t.0 - v) < 0.0005 { return t.1 }   // (as the instrument says it, where it is that value)
            return String(format: "%d%%", Int((v * 100).rounded()))
        }
    }

    // the host set a value: into Pung, in the order the host set them
    private func hostSet(_ a: AUParameterAddress, _ v: AUValue) {
        lock.lock()
        if values[a] == v { lock.unlock(); return }   // (what Pung itself told the host comes back here: not again)
        values[a] = v
        let id = rack
        lock.unlock()
        if id != 0 { queue.async { PungRackSetParam(id, Int32(a), Double(v)) } }
    }

    /// the instance has its rack: what the host set meanwhile goes in, and from now on the values move both ways
    func start(rack id: Int32, render rr: OpaquePointer) {
        lock.lock(); rack = id; let set = values; lock.unlock()
        queue.async {
            for (a, v) in set where v != 0 { PungRackSetParam(id, Int32(a), Double(v)) }   // (0: as a new rack is)
        }
        let t = DispatchSource.makeTimerSource(queue: queue)
        t.schedule(deadline: .now() + 0.1, repeating: 0.1)
        t.setEventHandler { [weak self] in self?.step(id, rr) }
        t.resume()
        timer = t
    }

    private func step(_ id: Int32, _ rr: OpaquePointer) {
        // the host's automation that came with blocks
        var a: Int32 = 0, v: Float = 0
        while pung_rr_take_param(rr, &a, &v) != 0 {
            lock.lock(); values[AUParameterAddress(a)] = v; lock.unlock()
            PungRackSetParam(id, a, Double(v))
        }
        // what plays, told to the host
        var p: UnsafeMutableRawPointer?
        let n = PungRackParams(id, &p)
        guard n > 0, let p else { return }
        let d = Data(bytes: p, count: Int(n))
        free(p)
        guard let specs = try? JSONDecoder().decode([Spec].self, from: d) else { return }
        lock.lock(); let renamed = specs.contains { names[$0.a] != $0.n }; lock.unlock()
        if renamed {
            let t = make(specs)
            tree = t
            DispatchQueue.main.async { self.treeChanged?(t) }
            return
        }
        var moved = [(AUParameter, AUValue)]()
        lock.lock()
        for s in specs {
            let addr = AUParameterAddress(s.a), nv = AUValue(s.v)
            if let t = s.t { texts[addr] = (nv, t) }
            if let old = values[addr], abs(old - nv) > 0.0001, let par = tree.parameter(withAddress: addr) {
                values[addr] = nv
                moved.append((par, nv))
            }
        }
        lock.unlock()
        for (par, nv) in moved { par.setValue(nv, originator: nil) }   // (comes back through hostSet as no change)
    }
}
