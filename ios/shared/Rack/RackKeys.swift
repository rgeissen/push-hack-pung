// Keys: every chain where it sits on the keyboard (the owner, 2026-12-20: "yes implement keyboard mode"; the mockup's
// third direction, https://claude.ai/artifact/FhM8Temdsd3nL1ewQ1WrT4). The 88 keys across the width, lit in each chain's
// hue by the keys it holds now; above them each chain a band over its keys. A chain's zone is set by dragging its band's
// edges, or by playing its lowest and its highest key (on any keyboard that reaches the rack, or on this one): it is
// written as the Channel & keys sheet writes it (key_lo, key_hi).
import SwiftUI
import UIKit

struct RackKeys: View {
    let store: RackStore
    /// a zone being set by playing: the chain, and the keys struck since the press
    @State private var learning: Learn?
    /// a band's edge being dragged: the zone as it stands under the finger
    @State private var drag: (id: Int, lo: Int, hi: Int)?

    struct Learn: Equatable { let chain: Int; var since: UInt64; var keys: [Int] }

    static let first = 21, last = 108   // A0 to C8: the 88 keys
    /// the keyboard's share of the view, whatever the number of chains (the owner, 2026-12-20: "the keys should always
    /// spawn a designated area of the screen ... size relative to overall screen estate"), and never under a finger's 120
    static let headHeight: CGFloat = 64, keysShare: CGFloat = 0.4, keysLeast: CGFloat = 120

    var body: some View {
        GeometryReader { g in
            // the keyboard has its own share of the view, the same with one chain as with sixteen; the bands stand on the
            // keys they cover, in the rack's order (its first chain on top, its last on the keys), and share what is left
            // between them: every chain in view, as in the overview (sixteen on a portrait iPad are 30 points each, the
            // selected band's ends still a finger wide), scrolling only past what a band's name needs (26 points)
            let kb = KeyGeometry(width: g.size.width - 32)
            let n = max(1, store.chains.count)
            let room = g.size.height - 28 - Self.headHeight - 14
            let keysH = max(Self.keysLeast, (g.size.height * Self.keysShare).rounded())
            let area = max(44, room - keysH - 6)
            let gap: CGFloat = n > 8 ? 3 : 6
            let rh = max(26, (area - CGFloat(n - 1) * gap) / CGFloat(n))
            let bands = CGFloat(n) * rh + CGFloat(n - 1) * gap
            VStack(alignment: .leading, spacing: 14) {
                head.frame(minHeight: Self.headHeight, alignment: .top)
                Spacer(minLength: 0)
                VStack(spacing: 6) {
                    ScrollView {
                        ZStack(alignment: .topLeading) {
                            octaveGuides(kb).frame(height: bands)
                            ForEach(Array(store.chains.enumerated()), id: \.element.id) { i, c in
                                band(c, index: i, kb: kb, height: rh).offset(y: CGFloat(i) * (rh + gap))
                            }
                        }
                        .frame(width: kb.width, height: bands, alignment: .topLeading)
                        .coordinateSpace(name: "keys")   // (a band's ends are dragged in the keyboard's own measure)
                    }
                    .defaultScrollAnchor(.bottom)
                    .frame(height: min(bands, area))
                    keyboard(kb, height: keysH).frame(width: kb.width, height: keysH)
                }
            }
            .padding(.horizontal, 16).padding(.vertical, 14)
        }
        .background(RackLook.ground)
        .onChange(of: store.struck) { _, st in
            guard var l = learning else { return }
            let new = st.filter { $0.n > l.since }
            guard let top = new.last?.n else { return }
            l.since = top   // (each key struck counted once)
            learning = l
            heard(new.map(\.key))
        }
    }

    // ---- the head: what to do, and the selected chain's two ways to set its keys ----

    private var head: some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(learnWords ?? "Each chain plays the keys under its band.").font(.headline)
                    .foregroundStyle(learning == nil ? RackLook.fg : RackLook.soundInk).fixedSize(horizontal: false, vertical: true)
                Text(learning == nil ? "Drag a band's ends to set its keys, or choose a chain and play its lowest and highest key."
                                     : "On your keyboard or on the keys below.")
                    .font(.subheadline).foregroundStyle(RackLook.muted).fixedSize(horizontal: false, vertical: true)
            }
            .layoutPriority(1)
            .accessibilityElement(children: .combine)
            Spacer(minLength: 8)
            if let c = store.chain(store.selection) {
                if learning == nil {
                    Button { start(c) } label: { Label("Set by playing", systemImage: "pianokeys").fixedSize() }
                        .buttonStyle(.bordered).controlSize(.large)
                        .accessibilityLabel("Set the keys of \(c.name) by playing")
                    Button { Task { await store.set(c.id, ["key_lo": 0, "key_hi": 127]) } } label: { Text("All keys").fixedSize() }
                        .buttonStyle(.bordered).controlSize(.large)
                        .disabled(c.keyLo == 0 && c.keyHi == 127)
                        .accessibilityLabel("\(c.name) plays all keys")
                } else {
                    Button(role: .cancel) { learning = nil } label: { Text("Cancel").fixedSize() }.buttonStyle(.bordered).controlSize(.large)
                }
            }
        }
    }

    private var learnWords: String? {
        guard let l = learning, let c = store.chain(l.chain) else { return nil }
        return l.keys.isEmpty ? "Play the lowest key of \(c.name)" : "\(RackText.note(l.keys[0])), now its highest key"
    }

    private func start(_ c: RackChain) {
        learning = Learn(chain: c.id, since: store.struck.last?.n ?? 0, keys: [])
        UISelectionFeedbackGenerator().selectionChanged()
    }

    /// keys struck while a zone is being set: the first two make it, lowest to highest
    private func heard(_ keys: [Int]) {
        guard var l = learning, !keys.isEmpty else { return }
        l.keys.append(contentsOf: keys)
        if l.keys.count >= 2 {
            let lo = min(l.keys[0], l.keys[1]), hi = max(l.keys[0], l.keys[1])
            learning = nil
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            Task { await store.set(l.chain, ["key_lo": lo, "key_hi": hi]) }
        } else {
            learning = l
            UISelectionFeedbackGenerator().selectionChanged()
        }
    }

    // ---- the bands ----

    private func zone(_ c: RackChain) -> (Int, Int) {
        if let d = drag, d.id == c.id { return (d.lo, d.hi) }
        return (c.keyLo, c.keyHi)
    }

    private func band(_ c: RackChain, index: Int, kb: KeyGeometry, height: CGFloat) -> some View {
        let (lo, hi) = zone(c)
        let x1 = kb.left(max(Self.first, min(Self.last, lo))), x2 = kb.right(max(Self.first, min(Self.last, hi)))
        let w = max(44, x2 - x1)
        // (a zone narrower than a finger is drawn a finger wide, centred on its keys, and kept on the keyboard)
        let x = x2 - x1 >= 44 ? x1 : max(0, min(kb.width - 44, (x1 + x2) / 2 - 22))
        let hue = RackLook.hue(index)
        let sel = store.selection == c.id
        let holds = !(store.heldKeys[c.id] ?? []).isEmpty
        let words = (lo == 0 && hi == 127) ? "all keys" : "\(RackText.note(lo))–\(RackText.note(hi))"
        return ZStack {
            RoundedRectangle(cornerRadius: 8).fill(hue.opacity(sel ? 0.30 : 0.20))
            RoundedRectangle(cornerRadius: 8).strokeBorder(hue.opacity(sel ? 1 : 0.7), lineWidth: sel ? 2 : 1)
            HStack(spacing: 8) {
                Text(c.name).font(.subheadline.weight(.semibold)).lineLimit(1).minimumScaleFactor(0.6)
                if w > 170 { Text(words).font(.caption.monospaced()).foregroundStyle(RackLook.soft).lineLimit(1).minimumScaleFactor(0.6) }
                // (its Sound, where the chain is not simply named after it)
                if w > 260, let s = c.instrument?.name, s != c.name, !c.name.hasPrefix(s + " ") {
                    Text(s).font(.caption).foregroundStyle(RackLook.soft).lineLimit(1)
                }
            }
            .padding(.horizontal, sel ? 50 : 10)
        }
        .shadow(color: holds ? hue : .clear, radius: holds ? 6 : 0)
        .frame(width: w, height: height)
        .overlay(alignment: .leading) { if sel { handle(c, lo: true, kb: kb, hue: hue) } }
        .overlay(alignment: .trailing) { if sel { handle(c, lo: false, kb: kb, hue: hue) } }
        .contentShape(Rectangle())
        .onTapGesture { store.selection = c.id; UISelectionFeedbackGenerator().selectionChanged() }
        .offset(x: x)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(c.name), \(lo == 0 && hi == 127 ? "all keys" : RackText.note(lo) + " to " + RackText.note(hi))")
        .accessibilityAddTraits(sel ? [.isButton, .isSelected] : .isButton)
        .accessibilityAction { store.selection = c.id }
        .accessibilityAction(named: "Lowest key up") { nudge(c, lo: true, by: 1) }
        .accessibilityAction(named: "Lowest key down") { nudge(c, lo: true, by: -1) }
        .accessibilityAction(named: "Highest key up") { nudge(c, lo: false, by: 1) }
        .accessibilityAction(named: "Highest key down") { nudge(c, lo: false, by: -1) }
        .accessibilityAction(named: "Set by playing") { store.selection = c.id; start(c) }
        .accessibilityIdentifier("rack.band.\(c.id)")
    }

    private func nudge(_ c: RackChain, lo: Bool, by d: Int) {
        var a = c.keyLo, b = c.keyHi
        if lo { a = max(0, min(b, a + d)) } else { b = min(127, max(a, b + d)) }
        Task { await store.set(c.id, ["key_lo": a, "key_hi": b]) }
    }

    /// a band's end, under a finger (44 points): dragged, it follows the keys; let go, the zone is written
    private func handle(_ c: RackChain, lo: Bool, kb: KeyGeometry, hue: Color) -> some View {
        Circle().fill(RackLook.fg).frame(width: 22, height: 22)
            .overlay(Circle().strokeBorder(hue, lineWidth: 3))
            .shadow(color: .black.opacity(0.45), radius: 4, y: 2)
            .frame(width: 44, height: 44).contentShape(Rectangle())
            .gesture(DragGesture(coordinateSpace: .named("keys")).onChanged { v in
                let k = kb.key(at: v.location.x)
                let (a, b) = zone(c)
                let nlo = lo ? min(k, b) : a, nhi = lo ? b : max(k, a)
                if drag?.lo != nlo || drag?.hi != nhi { UISelectionFeedbackGenerator().selectionChanged() }
                drag = (c.id, nlo, nhi)
            }.onEnded { _ in
                if let d = drag { Task { await store.set(d.id, ["key_lo": d.lo, "key_hi": d.hi]); drag = nil } }
            })
            .accessibilityHidden(true)   // (VoiceOver moves an end by the band's actions)
            .accessibilityIdentifier(lo ? "rack.band.lo" : "rack.band.hi")
    }

    private func octaveGuides(_ kb: KeyGeometry) -> some View {
        Canvas { ctx, size in
            for m in stride(from: 24, through: Self.last, by: 12) {
                let x = kb.left(m)
                ctx.fill(Path(CGRect(x: x, y: 0, width: 1, height: size.height)), with: .color(RackLook.line.opacity(0.6)))
            }
        }
        .accessibilityHidden(true)
    }

    // ---- the keyboard ----

    private func keyboard(_ kb: KeyGeometry, height: CGFloat) -> some View {
        let lit = litKeys()
        let ring: Set<Int> = {
            guard let c = store.chain(store.selection) else { return [] }
            let (a, b) = zone(c)
            return [a, b]
        }()
        return Canvas { ctx, size in
            for m in Self.first...Self.last where !kb.black(m) {
                let r = CGRect(x: kb.left(m), y: 0, width: kb.whiteWidth - 1, height: size.height)
                ctx.fill(Path(roundedRect: r, cornerRadius: 3), with: .color(lit[m] ?? Color(white: 0.9)))
                if ring.contains(m) { ctx.stroke(Path(roundedRect: r.insetBy(dx: 1, dy: 1), cornerRadius: 3), with: .color(RackLook.sound), lineWidth: 2) }
                if m % 12 == 0 {
                    ctx.draw(Text(RackText.note(m)).font(.system(size: 9, design: .monospaced)).foregroundColor(Color(white: 0.3)),
                             at: CGPoint(x: r.midX, y: size.height - 9))
                }
            }
            for m in Self.first...Self.last where kb.black(m) {
                let r = CGRect(x: kb.left(m), y: 0, width: kb.blackWidth, height: size.height * 0.62)
                ctx.fill(Path(roundedRect: r, cornerRadius: 2), with: .color(lit[m] ?? Color(white: 0.09)))
                if ring.contains(m) { ctx.stroke(Path(roundedRect: r.insetBy(dx: 1, dy: 1), cornerRadius: 2), with: .color(RackLook.sound), lineWidth: 2) }
            }
        }
        .background(Color(white: 0.06), in: RoundedRectangle(cornerRadius: 6))
        .contentShape(Rectangle())
        // a key pressed here counts while a zone is being set by playing
        .gesture(SpatialTapGesture().onEnded { v in
            if learning != nil { heard([kb.key(at: v.location.x, y: v.location.y, height: height)]) }
        })
        .accessibilityElement()
        .accessibilityLabel("Keyboard")
        .accessibilityValue(litWords(lit))
        .accessibilityIdentifier("rack.keyboard")
    }

    /// each key a chain holds now, in its chain's hue (a key two chains hold: the first one's)
    private func litKeys() -> [Int: Color] {
        var out = [Int: Color]()
        for (i, c) in store.chains.enumerated().reversed() {
            for k in store.heldKeys[c.id] ?? [] { out[k] = RackLook.hue(i) }
        }
        return out
    }

    private func litWords(_ lit: [Int: Color]) -> String {
        lit.isEmpty ? "no keys held" : lit.keys.sorted().map(RackText.note).joined(separator: ", ") + " held"
    }
}

/// where each of the 88 keys is across a width: 52 white keys side by side, the black ones between them
struct KeyGeometry {
    let width: CGFloat
    var whiteWidth: CGFloat { width / 52 }
    var blackWidth: CGFloat { whiteWidth * 0.62 }

    func black(_ m: Int) -> Bool { [1, 3, 6, 8, 10].contains(((m % 12) + 12) % 12) }

    /// white keys from A0 (21) before m
    private func whitesBefore(_ m: Int) -> Int {
        var n = 0
        var k = RackKeys.first
        while k < m { if !black(k) { n += 1 }; k += 1 }
        return n
    }

    func left(_ m: Int) -> CGFloat {
        let m = max(RackKeys.first, min(RackKeys.last, m))
        return black(m) ? CGFloat(whitesBefore(m)) * whiteWidth - blackWidth / 2 : CGFloat(whitesBefore(m)) * whiteWidth
    }

    func right(_ m: Int) -> CGFloat { left(m) + (black(m) ? blackWidth : whiteWidth) }

    /// the key under x (a band's end: the nearest key, white or black)
    func key(at x: CGFloat) -> Int {
        var best = RackKeys.first, d = CGFloat.greatestFiniteMagnitude
        for m in RackKeys.first...RackKeys.last {
            let c = (left(m) + right(m)) / 2
            if abs(c - x) < d { d = abs(c - x); best = m }
        }
        return best
    }

    /// the key under a finger on the keyboard: a black key where it reaches, else the white one
    func key(at x: CGFloat, y: CGFloat, height: CGFloat) -> Int {
        if y < height * 0.62 {
            for m in RackKeys.first...RackKeys.last where black(m) && x >= left(m) && x < right(m) { return m }
        }
        for m in RackKeys.first...RackKeys.last where !black(m) && x >= left(m) && x < right(m) { return m }
        return key(at: x)
    }
}
