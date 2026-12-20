// A keyboard to play, docked under the Rack and under Chain (the owner, 2026-12-20, of the mockup's "Keys · plays the
// chosen sound": "I like this approach of the keys - but I have never seen it in the app"). Until then the only keyboard
// was Keys' 88, which sets zones and plays nothing: a player without a MIDI keyboard had nothing to play with.
//
// It plays the chain shown (the one chosen in the Rack, or open in Chain), named in its head; with no chain chosen it
// plays the rack by its zones, as a keyboard plugged in would. Real multi-touch: chords, and a finger sliding along the
// keys plays each it reaches. Two octaves and a few keys, moved by octaves. The keys a chain holds light in its hue,
// from whatever plays them (this keyboard, a MIDI keyboard, a host). Shown or folded by the bar's keyboard button, kept
// per place: shown in the app, folded in a host's window until the player shows it.
import SwiftUI
import UIKit

struct RackPlayKeys: View {
    let store: RackStore
    /// the octave the keyboard begins on (C3 = 60, as Ableton has it), kept
    @AppStorage("pung.playkeys.from") private var from = 60

    private var chain: RackChain? { store.chain(store.selection) }

    var body: some View {
        VStack(spacing: 6) {
            HStack(spacing: 10) {
                Text(chain.map { "KEYS · PLAYS \($0.name.uppercased())" } ?? "KEYS · PLAYS THE RACK BY ITS ZONES")
                    .font(.caption.monospaced().weight(.medium)).foregroundStyle(RackLook.muted)
                    // (never cut: where the window is narrow a long chain's name takes a second line; build 10's audit
                    // found "KEYS · PLAYS BRAIDS 11" cut beside the open sections)
                    .lineLimit(2).fixedSize(horizontal: false, vertical: true).layoutPriority(1)
                Spacer(minLength: 8)
                // the last key Pung heard, from any keyboard (the rack's own record: RackMoving.played)
                if let last = store.struck.last {
                    Text("LAST \(RackText.note(last.key))").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.fg)
                        .fixedSize().accessibilityIdentifier("rack.playkeys.last")
                }
                Button { from = max(24, from - 12) } label: {
                    Image(systemName: "chevron.left").font(.subheadline.weight(.semibold)).frame(width: 44, height: 32)
                }
                .buttonStyle(.bordered).tint(RackLook.fg)
                .disabled(from <= 24)
                .accessibilityLabel("An octave down")
                Text("\(RackText.note(from))–\(RackText.note(from + 28))").font(.caption.monospaced()).foregroundStyle(RackLook.fg)
                    .frame(minWidth: 64).accessibilityLabel("Keys from \(RackText.note(from)) to \(RackText.note(from + 28))")
                Button { from = min(96, from + 12) } label: {
                    Image(systemName: "chevron.right").font(.subheadline.weight(.semibold)).frame(width: 44, height: 32)
                }
                .buttonStyle(.bordered).tint(RackLook.fg)
                .disabled(from >= 96)
                .accessibilityLabel("An octave up")
            }
            .padding(.horizontal, 16)
            PlayableKeys(from: from, count: 29, lit: lit(), play: { note, on in
                let ch = store.selection ?? 0, path = store.base + "/note"
                Task.detached(priority: .userInitiated) {
                    let body = (try? JSONSerialization.data(withJSONObject: ["note": note, "velocity": on ? 100 : 0, "chain": ch])) ?? Data()
                    _ = PungScheme.call("POST", path, body)
                }
            })
            .padding(.horizontal, 16).padding(.bottom, 10)
            .accessibilityIdentifier("rack.playkeys")
        }
        .padding(.top, 8)
        .background(RackLook.panel)
        .overlay(alignment: .top) { RackLook.line.frame(height: 1) }
    }

    /// each key a chain holds now, in its chain's hue
    private func lit() -> [Int: UIColor] {
        var out = [Int: UIColor]()
        for (i, c) in store.chains.enumerated().reversed() {
            for k in store.heldKeys[c.id] ?? [] { out[k] = UIColor(RackLook.hue(i)) }
        }
        return out
    }
}

/// the keys themselves: a UIKit view, for real multi-touch (SwiftUI's gestures follow one finger)
struct PlayableKeys: UIViewRepresentable {
    let from: Int
    let count: Int
    let lit: [Int: UIColor]
    let play: (Int, Bool) -> Void

    func makeUIView(context: Context) -> KeysView { KeysView() }
    func updateUIView(_ v: KeysView, context: Context) {
        if v.from != from || v.count != count { v.releaseAll() }
        v.from = from; v.count = count; v.lit = lit; v.play = play
        v.setNeedsDisplay()
    }

    final class KeysView: UIView {
        var from = 60, count = 29
        var lit = [Int: UIColor]()
        var play: (Int, Bool) -> Void = { _, _ in }
        private var down = [ObjectIdentifier: Int]()   // touch -> the key it holds

        override init(frame: CGRect) {
            super.init(frame: frame)
            isMultipleTouchEnabled = true
            backgroundColor = .clear
            contentMode = .redraw
            isAccessibilityElement = true
            accessibilityLabel = "Keyboard"
            accessibilityTraits = .allowsDirectInteraction   // (VoiceOver lets a finger play it)
        }
        required init?(coder: NSCoder) { fatalError() }

        private func black(_ m: Int) -> Bool { [1, 3, 6, 8, 10].contains(((m % 12) + 12) % 12) }
        private var whites: [Int] { (from..<(from + count)).filter { !black($0) } }
        private var whiteW: CGFloat { bounds.width / CGFloat(max(1, whites.count)) }

        private func rect(_ m: Int) -> CGRect {
            let ws = whites, w = whiteW
            if !black(m) {
                let i = ws.firstIndex(of: m) ?? 0
                return CGRect(x: CGFloat(i) * w, y: 0, width: w, height: bounds.height)
            }
            let i = ws.firstIndex(of: m - 1) ?? 0
            let bw = w * 0.6
            return CGRect(x: CGFloat(i + 1) * w - bw / 2, y: 0, width: bw, height: bounds.height * 0.6)
        }

        private func key(at p: CGPoint) -> Int? {
            for m in from..<(from + count) where black(m) && rect(m).contains(p) { return m }
            for m in from..<(from + count) where !black(m) && rect(m).contains(p) { return m }
            return nil
        }

        override func draw(_ r: CGRect) {
            let held = Set(down.values)
            for m in whites {
                let k = rect(m).insetBy(dx: 1, dy: 0)
                let path = UIBezierPath(roundedRect: k, byRoundingCorners: [.bottomLeft, .bottomRight], cornerRadii: CGSize(width: 7, height: 7))
                (held.contains(m) ? UIColor(RackLook.soundBack) : (lit[m] ?? UIColor(white: 0.97, alpha: 1))).setFill()
                path.fill()
                UIColor(white: 0.72, alpha: 1).setStroke(); path.lineWidth = 1; path.stroke()
                if m % 12 == 0 {
                    let s = NSAttributedString(string: RackText.note(m), attributes: [
                        .font: UIFont.monospacedSystemFont(ofSize: 10, weight: .regular), .foregroundColor: UIColor(white: 0.35, alpha: 1)])
                    let z = s.size()
                    s.draw(at: CGPoint(x: k.midX - z.width / 2, y: k.maxY - z.height - 6))
                }
            }
            for m in from..<(from + count) where black(m) {
                let k = rect(m)
                let path = UIBezierPath(roundedRect: k, byRoundingCorners: [.bottomLeft, .bottomRight], cornerRadii: CGSize(width: 4, height: 4))
                (held.contains(m) ? UIColor(RackLook.sound) : (lit[m] ?? UIColor(white: 0.09, alpha: 1))).setFill()
                path.fill()
            }
        }

        private func set(_ t: UITouch, to m: Int?) {
            let id = ObjectIdentifier(t), was = down[id]
            if was == m { return }
            if let was { down[id] = nil; if !down.values.contains(was) { play(was, false) } }
            if let m { let fresh = !down.values.contains(m); down[id] = m; if fresh { play(m, true) } }
            setNeedsDisplay()
        }

        func releaseAll() {
            for m in Set(down.values) { play(m, false) }
            down.removeAll()
        }

        override func touchesBegan(_ ts: Set<UITouch>, with e: UIEvent?) { for t in ts { set(t, to: key(at: t.location(in: self))) } }
        override func touchesMoved(_ ts: Set<UITouch>, with e: UIEvent?) { for t in ts { set(t, to: key(at: t.location(in: self))) } }
        override func touchesEnded(_ ts: Set<UITouch>, with e: UIEvent?) { for t in ts { set(t, to: nil) } }
        override func touchesCancelled(_ ts: Set<UITouch>, with e: UIEvent?) { for t in ts { set(t, to: nil) } }
    }
}
