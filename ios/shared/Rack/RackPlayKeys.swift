// The keyboard to play, docked under the Rack and under Chain (the owner, 2026-12-20: "I like this approach of the keys - but
// I have never seen it in the app"; grown into an instrument of its own on 2026-12-27, site/docs/KEYBOARD.md).
//
// It plays the chain shown (the one chosen in the Rack, or open in Chain), named in its head; with no chain chosen it
// plays the rack by its zones, as a keyboard plugged in would. Real multi-touch. It is as high as the player pulls it,
// and its range bar moves the keys and makes them wider or narrower: size comes first, everything a finger says rests on it.
// Nothing is here that a synth has (arpeggiator, chords, sequencer): only what the surface under the hand can do.
//
// What the fingers do goes to Pung finger by finger (src/rackkeys.go); Pung keeps the notes that are held, so none hangs
// when this view goes. The keys a chain holds light in its hue, from whatever plays them. Shown or folded by the bar's
// keyboard button, kept per place: shown in the app, folded in a host's window until the player shows it.
import CoreMotion
import SwiftUI
import UIKit

struct RackPlayKeys: View {
    let store: RackStore
    /// the keyboard's share of the height, set by its handle (RackScreen lays it out)
    @Binding var share: Double
    let room: CGFloat
    /// the hands are the Rack's, not this view's: a chord that is held goes on while the keys are folded or its instrument is
    /// opened (that is what one holds it for)
    let hands: KeyHands
    /// the lowest key shown (C3 = 60, as Ableton has it) and how wide a white key is, in points (0: as it suits the room, an
    /// octave at the least); both kept
    @AppStorage("pung.playkeys.from") private var from = 60
    @AppStorage("pung.playkeys.width") private var keyWidth = 0.0
    // (the strike's strength and a soft landing in tune: the owner's choice with his own hands, build 31, 2026-12-27)
    @AppStorage("pung.playkeys.loud") private var loud = KeyLoud.first
    @AppStorage("pung.playkeys.glide") private var glide = false
    @AppStorage("pung.playkeys.tune") private var tune = KeyTune.soft
    @AppStorage("pung.playkeys.slide") private var slide = false
    @AppStorage("pung.playkeys.press") private var press = false
    @AppStorage("pung.playkeys.rows") private var inRows = false
    @AppStorage("pung.playkeys.step") private var step = KeyStep.fourth
    @AppStorage("pung.playkeys.columns") private var columns = 0 // 0: as it suits the room
    @AppStorage("pung.playkeys.way") private var way = KeysWay.off
    @AppStorage("pung.playkeys.root") private var root = 0
    @AppStorage("pung.playkeys.scale") private var mask = KeyScale.mask(KeyScale.named[1].steps)
    @State private var scaling = false
    @State private var changing = false // a touch puts a key into the scale or takes it out
    @AppStorage("pung.playkeys.untaught") private var untaught = false // offered to learn the player's touch, and told later
    @AppStorage("pung.playkeys.hold") private var lastHold = KeyHold.next
    @State private var asking = false
    @Environment(\.dynamicTypeSize) private var type
    @State private var pulled: Double?
    @State private var keysSize = CGSize(width: 700, height: 330)
    private var keysWidth: CGFloat { keysSize.width }

    init(store: RackStore, share: Binding<Double>, room: CGFloat, hands: KeyHands) {
        self.store = store; _share = share; self.room = room; self.hands = hands
        _ = Self.fresh // (a touch test begins as a new player does, whatever the one before it left)
    }
    fileprivate static let fresh: Void = {
        guard CommandLine.arguments.contains("-pung-uitest"), !CommandLine.arguments.contains("-pung-uitest-again") else { return }
        let d = UserDefaults.standard
        for k in d.dictionaryRepresentation().keys where k.hasPrefix("pung.playkeys.") { d.removeObject(forKey: k) }
    }()

    private var chain: RackChain? { store.chain(store.selection) }
    private var scale: KeyScale { KeyScale(root: root, mask: mask) }
    private var span: KeySpan { KeySpan(from: from, whites: KeySpan.fitting(keysWidth, keyWidth)) }

    /// the rows, and how much of a piano they reach over (the range bar's frame)
    private var rows: KeyRows? {
        !inRows ? nil : KeyRows(from: from, columns: KeyRows.columns(keysWidth, columns), rows: KeyRows.rows(keysSize.height), step: step, scale: way == .only && !changing ? scale : nil)
    }
    private var shown: KeySpan {
        guard let r = rows else { return span }
        let a = KeySpan(from: r.low, whites: 1), b = KeySpan.all.lastIndex { $0 <= r.high } ?? a.first
        return KeySpan(first: a.first, whites: max(5, b - a.first + 1))
    }

    var body: some View {
        VStack(spacing: 8) {
            handle
            if loud == .strike, KeyStrike.shared.possible, hands.lesson != .none || !(hands.taught || untaught) {
                KeysLesson(hands: hands, later: { untaught = true }, place: { hands.learn(false); untaught = true; loud = .place }).padding(.horizontal, 16)
            }
            // (the two windows hang on the whole head, over the keys: one sees the keys take the scale on while it is chosen, and
            // a button that goes to another line with larger type does not take its window with it)
            KeysHead { range; controls }
                .background { Color.clear.popover(isPresented: $scaling, attachmentAnchor: .rect(.bounds), arrowEdge: .bottom) { KeysScale(way: $way, root: $root, mask: $mask) { scaling = false; changing = true } } }
                .background { Color.clear.popover(isPresented: $asking, attachmentAnchor: .rect(.bounds), arrowEdge: .bottom) { KeysSettings(hands: hands, teach: { asking = false; hands.learn(true) }, rows: $inRows, step: $step, loud: $loud, glide: $glide, tune: $tune, slide: $slide, press: $press) } }
            .padding(.horizontal, 16)
            HStack(spacing: 8) {
                KeysStrip(kind: .bend, hands: hands).frame(width: 46).accessibilityIdentifier("rack.playkeys.bend")
                KeysStrip(kind: .mod, hands: hands).frame(width: 46).accessibilityIdentifier("rack.playkeys.mod")
                PlayableKeys(span: span, rows: rows, lit: lit(), loud: loud == .strike ? KeyLoud.first : loud, glide: glide, tune: tune, slide: slide, press: press,
                             way: changing ? .light : way, scale: scale, change: changing ? { k in var s = scale; s.turn(k); mask = s.mask } : nil, hands: hands)
                    .accessibilityIdentifier("rack.playkeys")
                    .background(GeometryReader { g in Color.clear.onAppear { keysSize = g.size }.onChange(of: g.size) { _, z in keysSize = z } })
            }
            .padding(.horizontal, 16).padding(.bottom, 10)
        }
        .background(RackLook.panel)
        .overlay(alignment: .top) { RackLook.line.frame(height: 1) }
        .onAppear { aim() }
        .onChange(of: store.selection) { aim() }
        .onChange(of: glide) { aim() }
        .onChange(of: slide) { aim() }
        .onChange(of: press) { aim() }
        .onChange(of: loud, initial: true) { KeyStrike.shared.listen(loud == .strike) }
        .onDisappear { KeyStrike.shared.listen(false); if hands.pedal == .down { hands.pedal = .up } }
    }

    /// the top edge: pulled up or down it sets the height; what is played, and the last key or what the last touch came to
    private var handle: some View {
        // (with large type its words stand one under the other, below the handle; the same views, so that they grow and stay)
        let large = type >= (keysWidth < 420 ? .xLarge : .xxxLarge)
        let line = large ? AnyLayout(VStackLayout(alignment: .leading, spacing: 2)) : AnyLayout(HStackLayout(spacing: 10))
        return ZStack(alignment: large ? .top : .center) {
            line {
                Text(changing ? "TOUCH KEYS TO ADD OR REMOVE THEM" : chain.map { "KEYS · PLAYS \($0.name.uppercased())" } ?? "KEYS · PLAYS THE RACK BY ITS ZONES")
                    .font(.caption.monospaced().weight(changing ? .semibold : .medium)).foregroundStyle(changing ? RackLook.sound : RackLook.muted)
                    .lineLimit(2).fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: large ? 0 : 72).frame(maxHeight: large ? 0 : nil)
                if !hands.said.isEmpty {
                    Text(hands.said).font(.caption.monospaced()).foregroundStyle(RackLook.muted).lineLimit(2)
                        .accessibilityIdentifier("rack.playkeys.said")
                }
                // the last key Pung heard, from any keyboard (the rack's own record: RackMoving.played)
                if let last = store.struck.last {
                    Text("LAST \(RackText.note(last.key))").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.fg)
                        .fixedSize().accessibilityIdentifier("rack.playkeys.last")
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading).padding(.top, large ? 26 : 0)
            Capsule().fill(RackLook.muted.opacity(0.5)).frame(width: 56, height: 5)
                .frame(width: 120, height: 32).contentShape(Rectangle())
                .accessibilityElement().accessibilityLabel("Height of the keys")
                .accessibilityValue(share > 0.6 ? "Full" : "\(Int(share * 100)) percent")
                .accessibilityAdjustableAction { d in share = KeySpan.share(share + (d == .increment ? 0.1 : -0.1)) }
                .accessibilityAction { share = share > 0.6 ? KeySpan.usual : 1 }
                .accessibilityIdentifier("rack.playkeys.height")
        }
        .padding(.horizontal, 16).padding(.top, 2)
        .contentShape(Rectangle())
        .gesture(DragGesture(minimumDistance: 4, coordinateSpace: .global)
            .onChanged { g in
                if pulled == nil { pulled = share }
                share = KeySpan.share((pulled ?? share) - g.translation.height / max(1, room))
            }
            .onEnded { _ in pulled = nil })
        .onTapGesture(count: 2) { withAnimation(.snappy(duration: 0.25)) { share = share > 0.6 ? KeySpan.usual : 1 } }
    }

    private var range: some View {
        KeysRange(span: shown, lit: lit()) { s in
            from = s.from
            if inRows { // its ends make more or fewer pads of a row
                if s.whites != shown.whites { columns = max(4, min(16, KeyRows.columns(keysWidth, columns) + s.whites - shown.whites)) }
            } else if s.whites != shown.whites {
                keyWidth = Double(keysWidth) / Double(s.whites)
            }
        }
        .frame(height: 44)
    }

    @ViewBuilder private var controls: some View {
        HStack(spacing: 5) {
            Text("Sustain").font(.subheadline.weight(.semibold))
            if hands.pedal == .kept { Image(systemName: "lock.fill").font(.footnote) }
        }
        .foregroundStyle(hands.pedal == .up ? RackLook.fg : RackLook.sound).padding(.horizontal, 20).frame(minHeight: 44)
        .background(hands.pedal == .up ? RackLook.fg.opacity(0.07) : RackLook.soundBack, in: Capsule()).fixedSize()
        .accessibilityHidden(true)
        .overlay { SustainPad(pedal: Bindable(hands).pedal).accessibilityIdentifier("rack.playkeys.sustain") } // (it takes the finger; what is seen is drawn here)
        Menu {
            Picker("Hold", selection: Bindable(hands).hold) { ForEach(KeyHold.allCases, id: \.self) { Text($0.word).tag($0) } }
            Button("Let everything go", systemImage: "hand.raised") { hands.letGo() }
        } label: {
            pill("Hold", hands.hold.short, on: hands.hold != .off)
        } primaryAction: {
            hands.hold = hands.hold == .off ? lastHold : .off
        }
        .onChange(of: hands.hold) { _, h in if h != .off { lastHold = h } }
        .accessibilityLabel("Hold").accessibilityValue(hands.hold.word).accessibilityIdentifier("rack.playkeys.hold")
        Button { if changing { changing = false } else { scaling = true } } label: {
            if changing { pill("Scale", "Done", on: true) } else { pill("Scale", way == .off ? "Off" : scale.name, on: way != .off) }
        }
        .buttonStyle(.plain).hoverEffect()
        .accessibilityLabel("Scale").accessibilityValue(changing ? "Changing by touch" : way == .off ? "Off" : scale.name + ", " + way.word)
        .accessibilityIdentifier("rack.playkeys.scale")
        Button { asking = true } label: {
            Image(systemName: "slider.horizontal.3").font(.body.weight(.semibold)).foregroundStyle(RackLook.fg)
                .frame(width: 52, height: 44).background(RackLook.fg.opacity(0.07), in: Capsule())
        }
        .buttonStyle(.plain).hoverEffect()
        .accessibilityLabel("How the keys play").accessibilityIdentifier("rack.playkeys.settings")
    }

    private func pill(_ name: String, _ value: String, on: Bool) -> some View {
        HStack(spacing: 6) {
            Text(name).font(.subheadline.weight(.semibold))
            Text(value).font(.footnote.weight(.medium)).foregroundStyle(on ? RackLook.sound : RackLook.muted)
        }
        .foregroundStyle(on ? RackLook.sound : RackLook.fg).padding(.horizontal, 16).frame(minHeight: 44)
        .background(on ? RackLook.soundBack : RackLook.fg.opacity(0.07), in: Capsule()).fixedSize()
    }

    /// which chain the hands play, and whether a finger may say more than on and off there
    private func aim() { hands.aim(base: store.base, chain: store.selection ?? 0, glide: glide, slide: slide, press: press) }

    /// each key a chain holds now, in its chain's hue
    private func lit() -> [Int: UIColor] {
        var out = [Int: UIColor]()
        for (i, c) in store.chains.enumerated().reversed() {
            for k in store.heldKeys[c.id] ?? [] { out[k] = UIColor(RackLook.hue(i)) }
        }
        return out
    }
}

/// The keys' head: the range bar and beside it the controls, as wide as they are; where the bar would be left too little it
/// has a line of its own, and the controls as many as they need. (One layout that wraps, not several to choose from: a
/// control stays the same one while the type grows.)
private struct KeysHead: Layout {
    private let gap: CGFloat = 10, least: CGFloat = 220
    private func rows(_ w: CGFloat, _ v: Subviews) -> [(y: CGFloat, h: CGFloat, items: [(Int, CGFloat, CGFloat)])] {
        let z = v.map { $0.sizeThatFits(.unspecified) }, bar: CGFloat = 44
        let rest = z.dropFirst().reduce(0) { $0 + $1.width + gap }, high = max(bar, z.dropFirst().map(\.height).max() ?? 0)
        if w - rest >= least {
            var x = w - rest + gap, one: [(Int, CGFloat, CGFloat)] = [(0, 0, w - rest)]
            for i in 1..<v.count { one.append((i, x, z[i].width)); x += z[i].width + gap }
            return [(0, high, one)]
        }
        var out: [(y: CGFloat, h: CGFloat, items: [(Int, CGFloat, CGFloat)])] = [(0, bar, [(0, 0, w)])]
        var x: CGFloat = 0, y = bar + 8, line = [(Int, CGFloat, CGFloat)]()
        for i in 1..<v.count {
            if x > 0, x + z[i].width > w { out.append((y, high, line)); y += high + 8; x = 0; line = [] }
            line.append((i, x, min(w, z[i].width))); x += z[i].width + gap
        }
        out.append((y, high, line))
        return out
    }
    func sizeThatFits(proposal p: ProposedViewSize, subviews v: Subviews, cache: inout ()) -> CGSize {
        let w = p.width ?? 700, l = rows(w, v).last
        return CGSize(width: w, height: (l?.y ?? 0) + (l?.h ?? 44))
    }
    func placeSubviews(in b: CGRect, proposal: ProposedViewSize, subviews v: Subviews, cache: inout ()) {
        for r in rows(b.width, v) {
            for (i, x, w) in r.items {
                v[i].place(at: CGPoint(x: b.minX + x, y: b.minY + r.y + r.h / 2), anchor: .leading, proposal: ProposedViewSize(width: w, height: i == 0 ? 44 : nil))
            }
        }
    }
}

/// A window of the keys': as high as what is in it, whatever the size of the type, and it scrolls where the screen is lower.
/// (At a height of its own its last line stood on the edge, cut, as soon as the type was a little larger.)
private struct KeysWindow<Content: View>: View {
    @ViewBuilder let content: () -> Content
    @State private var high: CGFloat = 460

    var body: some View {
        ScrollView {
            content().padding(20)
                .background(GeometryReader { g in Color.clear.onAppear { high = g.size.height }.onChange(of: g.size.height) { _, h in high = h } })
        }
        .scrollBounceBehavior(.basedOnSize)
        .frame(minWidth: 300, idealWidth: 400, maxWidth: 480, minHeight: min(300, high), idealHeight: high, maxHeight: high)
        .tint(RackLook.sound)
        .presentationBackground(RackLook.panel) // (iOS's own is glass: black keys behind it and the words are gone)
    }
}

/// the scale and what the keys do with it. It is the keyboard's, not a sound's: it stays when another sound is loaded
private struct KeysScale: View {
    @Binding var way: KeysWay
    @Binding var root: Int
    @Binding var mask: Int
    let touch: () -> Void
    @Environment(\.dynamicTypeSize) private var size
    private var scale: KeyScale { KeyScale(root: root, mask: mask) }

    var body: some View {
        KeysWindow {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 8) {
                    Text("The keys").font(.headline)
                    Text(way.says).font(.footnote).foregroundStyle(RackLook.muted).fixedSize(horizontal: false, vertical: true)
                    Picker("The keys", selection: $way) { ForEach(KeysWay.allCases, id: \.self) { Text($0.word).tag($0) } }
                        .pickerStyle(.segmented).labelsHidden()
                }
                VStack(alignment: .leading, spacing: 8) {
                    Text("Root").font(.headline)
                    LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 6), count: size.isAccessibilitySize ? 3 : 6), spacing: 6) {
                        ForEach(0..<12, id: \.self) { n in
                            let name = KeyScale(root: n, mask: mask).spelling[n]
                            Button { root = n; on() } label: {
                                Text(name).font(.body.weight(.semibold)).foregroundStyle(n == root ? RackLook.sound : RackLook.fg)
                                    .lineLimit(1).minimumScaleFactor(0.4)
                                    .frame(maxWidth: .infinity, minHeight: 44)
                                    .background(n == root ? RackLook.soundBack : RackLook.fg.opacity(0.06), in: RoundedRectangle(cornerRadius: 9))
                            }
                            .buttonStyle(.plain).hoverEffect().accessibilityAddTraits(n == root ? .isSelected : [])
                            .accessibilityLabel("Root " + name.replacingOccurrences(of: "♭", with: " flat").replacingOccurrences(of: "♯", with: " sharp"))
                        }
                    }
                }
                HStack {
                    Text("Scale").font(.headline)
                    Spacer()
                    Menu {
                        ForEach(KeyScale.named.indices, id: \.self) { i in
                            Button { mask = KeyScale.mask(KeyScale.named[i].steps); on() } label: {
                                if scale.known == i { Label(KeyScale.named[i].name, systemImage: "checkmark") } else { Text(KeyScale.named[i].name) }
                            }
                        }
                    } label: {
                        HStack(spacing: 6) { Text(scale.kind).font(.body.weight(.semibold)).multilineTextAlignment(.trailing).fixedSize(horizontal: false, vertical: true); Image(systemName: "chevron.up.chevron.down").font(.footnote) }
                            .foregroundStyle(RackLook.sound).frame(minHeight: 44)
                    }
                    .accessibilityLabel("Scale").accessibilityValue(scale.kind).accessibilityIdentifier("rack.playkeys.kind")
                }
                Text(scale.steps.map { scale.spelling[(root + $0) % 12] }.joined(separator: "  ")).font(.callout.monospaced())
                    .foregroundStyle(RackLook.muted).fixedSize(horizontal: false, vertical: true).accessibilityIdentifier("rack.playkeys.tones")
                // (drawn here: iOS's own bordered button keeps its words on one line, and cut them with large type)
                Button { on(); touch() } label: {
                    HStack(spacing: 10) {
                        Image(systemName: "hand.tap")
                        Text("Change it by touching keys").multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                    }
                    .font(.body.weight(.medium)).foregroundStyle(RackLook.sound).padding(.horizontal, 16).padding(.vertical, 10).frame(minHeight: 44)
                    .background(RackLook.soundBack, in: RoundedRectangle(cornerRadius: 14))
                }
                .buttonStyle(.plain).hoverEffect().accessibilityLabel("Change it by touching keys")
            }
        }
    }
    /// a scale chosen while the keys do nothing with one: lit, at the least
    private func on() { if way == .off { way = .light } }
}

/// The strike learns its player: offered once, the first time the keys are there (the owner, who found it the best of the four,
/// had taught it before he compared), and held over the keys, stroke by stroke.
private struct KeysLesson: View {
    @Environment(\.dynamicTypeSize) private var type
    let hands: KeyHands
    let later: () -> Void
    let place: () -> Void
    private var words: (String, String) {
        switch hands.lesson {
        case .none: ("The keys feel how hard you strike", "Ten strokes, and they know your touch")
        case .soft(let n): ("Strike any key softly", n == 5 ? "Five times" : "\(n) more")
        case .hard(let n): ("Now strike hard", n == 5 ? "Five times" : "\(n) more")
        case .learned: ("Learned", "Play softly and loudly, and hear it")
        case .alike: ("Soft and hard felt the same", "On something soft the iPad hardly moves. Place goes by where on the key you strike")
        }
    }
    private var strokes: Int { // how many of the ten are made
        switch hands.lesson { case .none, .alike: 0; case .soft(let n): 5 - n; case .hard(let n): 10 - n; case .learned: 10 }
    }

    var body: some View {
        let line = type.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8)) : AnyLayout(HStackLayout(spacing: 14))
        return line {
            said.frame(maxWidth: .infinity, alignment: .leading)
            answers
        }
        .padding(.horizontal, 14).padding(.vertical, 8).frame(maxWidth: .infinity, alignment: .leading)
        .background(RackLook.soundBack, in: RoundedRectangle(cornerRadius: 12))
        .accessibilityElement(children: .contain).accessibilityIdentifier("rack.playkeys.lesson")
    }
    private var said: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(words.0).font(.subheadline.weight(.semibold)).foregroundStyle(RackLook.fg).fixedSize(horizontal: false, vertical: true).accessibilityIdentifier("rack.playkeys.lesson.says")
            Text(words.1).font(.footnote).foregroundStyle(RackLook.soft).fixedSize(horizontal: false, vertical: true)
        }
    }
    @ViewBuilder private var answers: some View {
        switch hands.lesson {
        case .none: button("Learn my touch", true) { hands.learn(true) }; button("Later", false, later)
        case .alike: button("Again", true) { hands.learn(true) }; button("Use Place", false, place)
        case .learned: dots
        default: dots; button("Stop", false) { hands.learn(false); later() }
        }
    }
    private var dots: some View {
        HStack(spacing: 5) { ForEach(0..<10, id: \.self) { i in Circle().fill(i < strokes ? RackLook.sound : RackLook.fg.opacity(0.15)).frame(width: 8, height: 8) } }
            .accessibilityHidden(true)
    }
    private func button(_ word: String, _ first: Bool, _ act: @escaping () -> Void) -> some View {
        Button(action: act) {
            Text(word).font(.subheadline.weight(.semibold)).foregroundStyle(first ? RackLook.sound : RackLook.fg).padding(.horizontal, 14).frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
                .multilineTextAlignment(.leading)
        }
        .buttonStyle(.plain).hoverEffect()
    }
}

/// how the finger plays: behind one button, so the keys keep the room
private struct KeysSettings: View {
    let hands: KeyHands
    let teach: () -> Void
    @Binding var rows: Bool
    @Binding var step: KeyStep
    @Binding var loud: KeyLoud
    @Binding var glide: Bool
    @Binding var tune: KeyTune
    @Binding var slide: Bool
    @Binding var press: Bool

    var body: some View {
        KeysWindow {
            VStack(alignment: .leading, spacing: 18) {
                row("Layout", rows ? "Rows of pads: a chord has one shape wherever you play it" : "Keys as on a piano") {
                    Picker("Layout", selection: $rows) { Text("Piano").tag(false); Text("Rows").tag(true) }
                }
                if rows {
                    row("The next row up", "How much higher the pad above is") {
                        Picker("The next row up", selection: $step) { ForEach(KeyStep.allCases, id: \.self) { Text($0.word).tag($0) } }
                    }
                }
                row("Loudness", loud.says) {
                    Picker("Loudness", selection: $loud) {
                        ForEach(KeyLoud.allCases.filter { $0 != .strike || KeyStrike.shared.possible }, id: \.self) { Text($0.word).tag($0) }
                    }
                }
                if loud == .strike {
                    Button { teach() } label: {
                        Label(hands.taught ? "Learn my touch again" : "Learn my touch", systemImage: "hand.tap").font(.body.weight(.medium)).foregroundStyle(RackLook.sound).frame(minHeight: 44).contentShape(Rectangle())
                    }
                    .buttonStyle(.plain).hoverEffect()
                }
                row("Sliding sideways", glide ? "The finger bends its note" : "The finger plays each key it reaches") {
                    Picker("Sliding sideways", selection: $glide) { Text("Keys").tag(false); Text("Glide").tag(true) }
                }
                if glide {
                    row("In tune", "How firmly a slide settles on the key it rests on") {
                        Picker("In tune", selection: $tune) { ForEach(KeyTune.allCases, id: \.self) { Text($0.word).tag($0) } }
                    }
                }
                Toggle(isOn: $slide) { said("Slide", "Up and down the key. " + (!slide ? "What the sound makes of it, or else brighter and darker" : hands.toneSlide ? "This sound has no use for it: it turns brighter and darker" : "The sound has its own use for it")) }.accessibilityIdentifier("rack.playkeys.slide")
                Toggle(isOn: $press) { said("Pressure", "More of the finger on the glass, or a Pencil's force. " + (!press ? "What the sound makes of it, or else louder and brighter" : hands.tonePress ? "This sound has no use for it: it turns louder and brighter" : "The sound has its own use for it")) }.accessibilityIdentifier("rack.playkeys.press")
            }
        }
    }
    private func said(_ a: String, _ b: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(a).font(.headline)
            Text(b).font(.footnote).foregroundStyle(RackLook.muted).fixedSize(horizontal: false, vertical: true)
        }
    }
    private func row<P: View>(_ a: String, _ b: String, @ViewBuilder _ p: () -> P) -> some View {
        VStack(alignment: .leading, spacing: 8) { said(a, b); p().pickerStyle(.segmented).labelsHidden() }
    }
}

/// Which keys are shown: from a white key on, so many white ones and the black ones between.
struct KeySpan: Equatable {
    static let usual = 0.36, lowest = 21, highest = 108
    static let all = (lowest...highest).filter { !black($0) } // the white keys of a piano
    static func black(_ m: Int) -> Bool { [1, 3, 6, 8, 10].contains(((m % 12) + 12) % 12) }
    static func share(_ s: Double) -> Double { min(1, max(0.24, s)) }
    static func fitting(_ width: CGFloat, _ key: Double) -> Int { key <= 0 ? max(8, fitting(width, 96)) : max(5, min(all.count, Int((Double(width) / max(20, key)).rounded()))) }

    let from: Int, whites: Int
    let first: Int // from's place among all white keys
    init(from f: Int, whites n: Int) {
        whites = max(1, min(Self.all.count, n))
        let i = Self.all.firstIndex(where: { $0 >= f }) ?? 0
        first = max(0, min(Self.all.count - whites, i))
        from = Self.all[first]
    }
    init(first i: Int, whites n: Int) { self.init(from: Self.all[max(0, min(Self.all.count - 1, i))], whites: n) }
    var to: Int { Self.all[first + whites - 1] }
    var keys: ClosedRange<Int> { from...to }
}

/// The whole keyboard, small: the frame is what is shown. Its middle moves it, its ends make more or fewer keys of it, and
/// a touch elsewhere brings it there.
private struct KeysRange: View {
    let span: KeySpan
    let lit: [Int: UIColor]
    let to: (KeySpan) -> Void
    @State private var began: (part: Int, span: KeySpan)?

    var body: some View {
        GeometryReader { g in
            let w = g.size.width / CGFloat(KeySpan.all.count)
            let x = CGFloat(span.first) * w, fw = CGFloat(span.whites) * w
            ZStack(alignment: .topLeading) {
                Canvas { c, z in
                    for (i, k) in KeySpan.all.enumerated() {
                        if let u = lit[k] { c.fill(Path(CGRect(x: CGFloat(i) * w, y: 0, width: w, height: z.height)), with: .color(Color(u))) }
                        if i > 0 { c.fill(Path(CGRect(x: CGFloat(i) * w, y: 9, width: 1, height: z.height - 18)), with: .color(RackLook.fg.opacity(0.16))) }
                        if k < KeySpan.highest, KeySpan.black(k + 1) {
                            let u = lit[k + 1].map { Color($0) } ?? RackLook.fg.opacity(0.32)
                            c.fill(Path(CGRect(x: CGFloat(i + 1) * w - w * 0.3, y: 0, width: w * 0.6, height: z.height * 0.4)), with: .color(u))
                        }
                    }
                }
                RoundedRectangle(cornerRadius: 9).fill(RackLook.sound.opacity(0.12))
                    .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(RackLook.sound, lineWidth: 2))
                    .overlay(alignment: .leading) { Capsule().fill(RackLook.sound).frame(width: 4, height: 20).padding(.leading, 6) }
                    .overlay(alignment: .trailing) { Capsule().fill(RackLook.sound).frame(width: 4, height: 20).padding(.trailing, 6) }
                    .frame(width: fw).offset(x: x)
            }
            .background(RackLook.fg.opacity(0.05)).clipShape(RoundedRectangle(cornerRadius: 9)).contentShape(Rectangle())
            .gesture(DragGesture(minimumDistance: 0)
                .onChanged { d in
                    if began == nil {
                        // an end is taken from both its sides, so that a narrow frame keeps a middle for the finger
                        let p = d.startLocation.x, end = min(20, fw / 5)
                        var s = span, part = 0
                        if p < x - 20 || p > x + fw + 20 { s = KeySpan(first: Int(p / w) - span.whites / 2, whites: span.whites); to(s) }
                        else if p < x + end { part = -1 } else if p > x + fw - end { part = 1 }
                        began = (part, s)
                    }
                    guard let b = began else { return }
                    let n = Int((d.translation.width / w).rounded()), s: KeySpan
                    switch b.part {
                    case -1:
                        let last = b.span.first + b.span.whites - 1, f = max(0, min(last - 4, b.span.first + n))
                        s = KeySpan(first: f, whites: last - f + 1)
                    case 1: s = KeySpan(first: b.span.first, whites: max(5, min(KeySpan.all.count - b.span.first, b.span.whites + n)))
                    default: s = KeySpan(first: b.span.first + n, whites: b.span.whites)
                    }
                    if s != span { to(s) }
                }
                .onEnded { _ in began = nil })
        }
        .accessibilityElement().accessibilityLabel("Range of the keys")
        .accessibilityValue("\(RackText.note(span.from)) to \(RackText.note(span.to))")
        .accessibilityAdjustableAction { d in to(KeySpan(first: span.first + (d == .increment ? 7 : -7), whites: span.whites)) }
        .accessibilityAction(named: "Wider keys") { to(KeySpan(first: span.first, whites: max(5, span.whites - 2))) }
        .accessibilityAction(named: "Narrower keys") { to(KeySpan(first: span.first, whites: span.whites + 2)) }
        .accessibilityIdentifier("rack.playkeys.range")
    }
}

/// how hard a key is struck: by the jolt of it (KeyStrike), by where on the key, by how much of the finger lands, or always alike
enum KeyLoud: String, CaseIterable {
    case strike, place, touch, fixed
    /// what a player begins with: the strike, where there is a sensor to feel it
    static var first: KeyLoud { KeyStrike.shared.possible ? .strike : .place }
    var word: String { switch self { case .strike: "Strike"; case .place: "Place"; case .touch: "Touch"; case .fixed: "Fixed" } }
    var says: String {
        switch self {
        case .strike: "How hard you strike, felt by the iPad's motion sensor"
        case .place: "Further down the key is louder"
        case .touch: "More of the finger on the glass is louder"
        case .fixed: "Every key alike"
        }
    }
}

/// What the keys do with a scale: nothing; its keys are lit; a key outside plays the nearest inside; only its keys are there.
enum KeysWay: String, CaseIterable {
    case off, light, correct, only
    var word: String { switch self { case .off: "Off"; case .light: "Light up"; case .correct: "Correct"; case .only: "Only these" } }
    var says: String {
        switch self {
        case .off: "Every key, as on a piano"
        case .light: "The scale's keys are coloured. Every key plays its own note"
        case .correct: "A key outside the scale plays the nearest note inside it"
        case .only: "Only the scale's keys, wider, and no wrong ones"
        }
    }
}

/// A scale: its root and which of the twelve steps above it are in it. One of the list, or changed by touching keys.
struct KeyScale: Equatable {
    static let named: [(name: String, steps: [Int])] = [
        ("Major", [0, 2, 4, 5, 7, 9, 11]), ("Minor", [0, 2, 3, 5, 7, 8, 10]), ("Dorian", [0, 2, 3, 5, 7, 9, 10]),
        ("Phrygian", [0, 1, 3, 5, 7, 8, 10]), ("Lydian", [0, 2, 4, 6, 7, 9, 11]), ("Mixolydian", [0, 2, 4, 5, 7, 9, 10]),
        ("Locrian", [0, 1, 3, 5, 6, 8, 10]), ("Harmonic Minor", [0, 2, 3, 5, 7, 8, 11]), ("Melodic Minor", [0, 2, 3, 5, 7, 9, 11]),
        ("Major Pentatonic", [0, 2, 4, 7, 9]), ("Minor Pentatonic", [0, 3, 5, 7, 10]), ("Blues", [0, 3, 5, 6, 7, 10]),
        ("Whole Tone", [0, 2, 4, 6, 8, 10]), ("Half-Whole Diminished", [0, 1, 3, 4, 6, 7, 9, 10]), ("Whole-Half Diminished", [0, 2, 3, 5, 6, 8, 9, 11]),
        ("Phrygian Dominant", [0, 1, 4, 5, 7, 8, 10]), ("Hungarian Minor", [0, 2, 3, 6, 7, 8, 11]), ("Double Harmonic", [0, 1, 4, 5, 7, 8, 11]),
        ("Hirajoshi", [0, 2, 3, 7, 8]), ("In Sen", [0, 1, 5, 7, 10]),
    ]
    static func mask(_ steps: [Int]) -> Int { steps.reduce(0) { $0 | 1 << $1 } }

    var root: Int, mask: Int
    init(root r: Int, mask m: Int) { root = ((r % 12) + 12) % 12; mask = (m & 0xfff) | 1 } // (its root is always in it)

    func has(_ m: Int) -> Bool { mask >> ((((m - root) % 12) + 12) % 12) & 1 == 1 }
    /// the nearest key inside; of two as near, the lower
    func nearest(_ m: Int) -> Int {
        for d in 0..<12 { if has(m - d) { return m - d }; if has(m + d) { return m + d } }
        return m
    }
    /// where a pitch comes to rest: the nearest tone of the scale
    func rest(_ p: Double) -> Double {
        let m = Int(p.rounded())
        return Double((m - 6...m + 6).filter(has).min { abs(Double($0) - p) < abs(Double($1) - p) } ?? m)
    }
    mutating func turn(_ m: Int) {
        let s = (((m - root) % 12) + 12) % 12
        if s != 0 { mask ^= 1 << s }
    }
    var steps: [Int] { (0..<12).filter { mask >> $0 & 1 == 1 } }
    var known: Int? { Self.named.firstIndex { Self.mask($0.steps) == mask } }
    var kind: String { known.map { Self.named[$0].name } ?? "Own" }

    /// The notes as one writes them in this scale: seven tones, seven letters (E♭ in C minor, D♯ in E major), with the root
    /// spelled the way that needs fewer signs. A scale of another number of tones takes the usual sharps or flats.
    var spelling: [String] {
        let letters = ["C", "D", "E", "F", "G", "A", "B"], natural = [0, 2, 4, 5, 7, 9, 11]
        let flats = ["C", "D♭", "D", "E♭", "E", "F", "G♭", "G", "A♭", "A", "B♭", "B"]
        var best: (signs: Int, names: [String])?
        if steps.count == 7 {
            for (l, n) in natural.enumerated() {
                let a = ((root - n + 18) % 12) - 6
                guard abs(a) <= 1 else { continue }
                var names = flats, signs = 0, ok = true
                for (i, s) in steps.enumerated() {
                    let k = (l + i) % 7, tone = (root + s) % 12, d = ((tone - natural[k] + 18) % 12) - 6
                    if abs(d) > 1 { ok = false; break }
                    signs += abs(d); names[tone] = letters[k] + (d == 1 ? "♯" : d == -1 ? "♭" : "")
                }
                if ok, best == nil || signs < best!.signs { best = (signs, names) }
            }
        }
        if let b = best { return b.names }
        return [2, 4, 6, 7, 9, 11].contains(root) && !steps.contains(3) ? RackText.noteNames : flats
    }
    /// "C minor": how a player says it
    var name: String { spelling[root] + " " + kind.lowercased() }
}

/// How far a row lies above the one below it: with every key there, in semitones; with only the scale's, in its steps.
enum KeyStep: String, CaseIterable {
    case fourth, third, octave
    var word: String { switch self { case .fourth: "Fourth"; case .third: "Third"; case .octave: "Octave" } }
    var semitones: Int { switch self { case .fourth: 5; case .third: 4; case .octave: 12 } }
    func degrees(_ n: Int) -> Int { switch self { case .fourth: min(3, max(1, n / 2)); case .third: min(2, max(1, n / 3)); case .octave: n } }
}

/// Rows of pads, as on a Push: along a row the next note, up a row a fourth (or a third, an octave) more, so that a chord
/// has one shape wherever it is played.
struct KeyRows: Equatable {
    let notes: [[Int]] // the lowest row first; a row ends where MIDI does
    init(from: Int, columns: Int, rows: Int, step: KeyStep, scale: KeyScale?) {
        if let sc = scale {
            let all = (0...127).filter(sc.has), i = all.firstIndex { $0 >= from } ?? 0, d = step.degrees(sc.steps.count)
            notes = (0..<rows).map { r in (0..<columns).compactMap { c in i + r * d + c < all.count ? all[i + r * d + c] : nil } }
        } else {
            notes = (0..<rows).map { r in (0..<columns).map { from + r * step.semitones + $0 }.filter { $0 <= 127 } }
        }
    }
    static func rows(_ height: CGFloat) -> Int { max(2, min(8, Int((height / 82).rounded()))) }
    static func columns(_ width: CGFloat, _ asked: Int) -> Int { asked > 0 ? max(4, min(16, asked)) : max(8, min(16, Int((width / 100).rounded()))) }
    var low: Int { notes.first?.first ?? 60 }
    var high: Int { notes.compactMap(\.last).max() ?? 72 }
}

/// how long a key sounds after the finger has left it (src/rackkeys.go keeps the notes)
enum KeyHold: String, CaseIterable {
    case off, on, one, next
    var word: String {
        switch self { case .off: "Off"; case .on: "Until pressed again"; case .one: "Until another key"; case .next: "Until the next chord" }
    }
    var short: String { switch self { case .off: "Off"; case .on: "On"; case .one: "One"; case .next: "Chord" } }
}

/// The strength of a strike. The glass feels none, the iPad's motion sensor feels the jolt: the strongest change of
/// acceleration around the touch, on a scale between this player's soft and hard. Nothing of it is kept or sent.
final class KeyStrike {
    static let shared = KeyStrike()
    private let motion = CMMotionManager()
    private let own = OperationQueue()
    private let lock = NSLock()
    private var seen = [(at: Double, jolt: Double)]()
    private var last: CMAcceleration?
    var possible: Bool { motion.isAccelerometerAvailable || pretended }
    /// a touch test has no sensor: five soft strokes, then hard ones (ios/rack-uitests)
    private let pretended = CommandLine.arguments.contains("-pung-uitest-strike")
    private var strokes = 0

    func listen(_ on: Bool) {
        guard motion.isAccelerometerAvailable, on != motion.isAccelerometerActive else { return }
        if !on { motion.stopAccelerometerUpdates(); return }
        own.maxConcurrentOperationCount = 1; own.qualityOfService = .userInteractive
        motion.accelerometerUpdateInterval = 0.01
        motion.startAccelerometerUpdates(to: own) { [weak self] d, _ in
            guard let self, let d else { return }
            lock.lock(); defer { lock.unlock() }
            if let l = last {
                let a = d.acceleration
                seen.append((d.timestamp, sqrt(pow(a.x - l.x, 2) + pow(a.y - l.y, 2) + pow(a.z - l.z, 2))))
                if seen.count > 64 { seen.removeFirst(seen.count - 64) }
            }
            last = d.acceleration
        }
    }

    /// the jolt of a touch that came at t (seconds since the iPad started, as UITouch has it). Waits, never on the main
    /// queue, until the sensor has told of the moments after it: 15 ms at the most.
    func jolt(at t: Double) -> Double {
        if pretended { strokes += 1; return strokes <= 5 ? 0.02 : 0.4 }
        for _ in 0..<8 {
            lock.lock(); let newest = seen.last?.at ?? 0; lock.unlock()
            if newest >= t + 0.008 || ProcessInfo.processInfo.systemUptime > t + 0.045 { break }
            usleep(2000)
        }
        lock.lock(); defer { lock.unlock() }
        return seen.filter { $0.at > t - 0.035 && $0.at < t + 0.02 }.map(\.jolt).max() ?? 0
    }
}

/// a jolt as loudness: evenly by its logarithm between the soft and the hard one learned
struct KeyTouch: Equatable {
    var soft = 0.012, hard = 0.30
    func loudness(_ jolt: Double) -> Int {
        guard jolt > 0, hard > soft else { return 64 }
        let v = (log(jolt) - log(soft)) / (log(hard) - log(soft))
        return max(1, min(127, Int((28 + 92 * v).rounded())))
    }
    /// five soft and five hard strikes, the middle of each; nil: they were too alike to tell apart
    static func learned(soft: [Double], hard: [Double]) -> KeyTouch? {
        guard soft.count > 2, hard.count > 2 else { return nil }
        let s = soft.sorted()[soft.count / 2], h = hard.sorted()[hard.count / 2]
        return s > 0 && h > s * 1.8 ? KeyTouch(soft: s, hard: h) : nil
    }
}

/// how firmly a slide is drawn to the note it comes to rest on
enum KeyTune: String, CaseIterable {
    case off, soft, firm
    var word: String { switch self { case .off: "Off"; case .soft: "Soft"; case .firm: "Firm" } }
    /// seconds until most of the way there; nil: never
    var pull: Double? { switch self { case .off: nil; case .soft: 0.22; case .firm: 0.06 } }
}

/// A finger's slide, up and down the key from where it landed: 64 there, 127 and 0 six tenths of the keys' height away.
/// The first few points change nothing, so a finger that only plays stays where the sound is.
enum KeySlide {
    static func value(from y0: Double, to y: Double, height: Double) -> Int {
        let d = y0 - y, free = 6.0
        guard abs(d) > free, height > 1 else { return 64 }
        let v = (abs(d) - free) / (height * 0.6 - free)
        return max(0, min(127, 64 + Int((d > 0 ? 63 : -64) * min(1, v))))
    }
}

/// A finger's pressure, 0 to 1. An iPad feels no force from a finger: more of it lies on the glass when it is pressed or
/// flattened, so it is how much the touch has grown since it landed. A Pencil's force is real.
struct KeyPress {
    static let pencil = 1000.0 // (added to a Pencil's 0 to 1, so the two are told apart)
    private var rest: Double?, age = 0.0, v = 0.0
    mutating func step(size: Double, dt: Double) -> Double {
        age += dt
        var want: Double
        if size >= Self.pencil {
            want = size - Self.pencil
        } else {
            // the touch is still landing: what it is after 70 ms is a finger at rest
            guard age > 0.07, let r = rest else { rest = max(rest ?? 0, size); return 0 }
            if size < r { rest = r + (size - r) * (1 - exp(-dt / 0.3)) } // (it landed flat and stood up)
            want = (size - (rest ?? size) - 1) / 18
        }
        want = max(0, min(1, want))
        v += (want - v) * (1 - exp(-dt / 0.05))
        return v < 0.004 ? 0 : v
    }
}

/// One finger's pitch while it glides, in semitones from its note: where it is over the keys, drawn to the nearest one
/// as it comes to rest. The first touch is always in tune, wherever on the key it lands; a vibrato is quicker than the
/// pull, so it stays.
struct KeyGlide {
    let note: Int, start: Double // where it landed, in keys
    private var mean: Double, pull = 0.0, roamed = false
    init(note: Int, at: Double) { self.note = note; start = at; mean = at }

    mutating func step(at p: Double, dt: Double, tune: KeyTune, scale: KeyScale? = nil) -> Double {
        // the way it landed beside the key's middle is let go over the first semitone
        let off = (start - Double(note)) * max(0, 1 - abs(p - start))
        let raw = p - off
        mean += (raw - mean) * (1 - exp(-dt / 0.12))
        if abs(raw - Double(note)) > 0.6 { roamed = true }
        guard let t = tune.pull, roamed else { pull = 0; return raw - Double(note) }
        // moving fast it is the finger's; at rest it is the key's
        let still = exp(-pow(abs(raw - mean) / 0.35, 2))
        let want = ((scale?.rest(mean) ?? mean.rounded()) - mean) * still
        pull += (want - pull) * (1 - exp(-dt / t))
        return raw + pull - Double(note)
    }
}

/// The hands on this keyboard: what the fingers do goes to Pung in the order they did it, on one queue (each key was a
/// task of its own until 2026-12-27, and a quick key's lift could overtake its touch and leave the note hanging). Moves
/// that wait for the same call are sent as one, the last of each finger.
@Observable final class KeyHands {
    /// what the last touch came to
    private(set) var said = ""
    /// a finger may bend its own note: the instrument reads MPE. Else a glide reaches two semitones, the newest finger's
    private(set) var single = false
    /// this sound does nothing with it: Pung shapes the sound itself (src/racktone.h)
    private(set) var toneSlide = false
    private(set) var tonePress = false
    /// how far this player's touch is learned: five strokes softly, five hard (KeyTouch)
    enum Lesson: Equatable { case none, soft(Int), hard(Int), learned, alike }
    private(set) var lesson = Lesson.none
    private(set) var taught = false

    private struct Item { var chain: Int; var mpe: Bool; var range: Double; var body: [String: Any]; var struck: Double? }
    @ObservationIgnored private let name = UUID().uuidString
    @ObservationIgnored private let q = DispatchQueue(label: "pung.playkeys", qos: .userInteractive)
    @ObservationIgnored private let lock = NSLock()
    @ObservationIgnored private var wait = [Item]()
    @ObservationIgnored private var asked = false
    @ObservationIgnored private var base = ""
    @ObservationIgnored private var chain = 0
    @ObservationIgnored private var range = 0.0 // semitones to a full bend, as the instrument says it; 0: MPE's 48
    @ObservationIgnored private var feel = KeyTouch()
    @ObservationIgnored private var softs = [Double]()
    @ObservationIgnored private var hards = [Double]()

    init() {
        _ = RackPlayKeys.fresh // (before anything kept is read)
        let d = UserDefaults.standard, s = d.double(forKey: "pung.playkeys.strike.soft"), h = d.double(forKey: "pung.playkeys.strike.hard")
        if s > 0, h > s { feel = KeyTouch(soft: s, hard: h); taught = true }
    }

    func aim(base: String, chain: Int, glide: Bool, slide: Bool, press: Bool) {
        self.base = base; self.chain = chain
        single = false; range = 0; said = ""
        if !glide && !slide && !press && !asked { return }
        asked = glide || slide || press // (switched off, it is said once more: Pung's own tone ends)
        let mine = asked
        // A finger's own expression is asked for: an instrument with an MPE switch of its own gets it turned on
        q.async { [self] in
            let (code, data) = PungScheme.call("POST", base + "/keys/expression", json(mine ? ["chain": chain, "mpe": true, "slide": slide, "press": press] : ["chain": chain]))
            let r = code == 200 ? (try? JSONSerialization.jsonObject(with: data) as? [String: Any]) : nil
            let on = (r?["expression"] as? String) == "on"
            DispatchQueue.main.async { [self] in
                guard self.chain == chain, mine else { return }
                toneSlide = r?["tone_slide"] as? Bool ?? false
                tonePress = r?["tone_press"] as? Bool ?? false
                single = on
                range = (r?["range"] as? NSNumber)?.doubleValue ?? 0
                said = on ? "Every finger by itself" : (glide ? "Newest finger, two semitones" : "Newest finger only")
            }
        }
    }

    func say(_ s: String) { said = s }

    /// what one finger did. struck: when it landed, where its loudness is the strike's (known a moment later, on the queue)
    func send(_ ev: [String: Any], struck: Double? = nil) {
        put(Item(chain: chain, mpe: single, range: range, body: ["ev": ev], struck: struck))
    }
    /// how the notes are kept; Pung keeps them (src/rackkeys.go), so they outlast the view the finger was on
    var hold = KeyHold.off { didSet { if hold != oldValue { put(["hold": hold.rawValue]) } } }
    var pedal = KeyPedal.up { didSet { if (pedal == .up) != (oldValue == .up) { put(["sustain": pedal != .up]) } } }
    func wheel(_ what: String, _ v: Double) { put(["wheel": [what: v]]) }
    /// every note of this keyboard let go
    func lift() { put(["lift": true]) }
    /// and every note the rack holds, whoever plays it
    func letGo() {
        lift()
        q.async { [self] in _ = PungScheme.call("POST", base + "/panic", json([:])) }
    }

    private func put(_ body: [String: Any]) { put(Item(chain: chain, mpe: single, range: range, body: body)) }
    private func put(_ i: Item) {
        lock.lock()
        if let l = wait.last, Self.overtakes(i.body, l.body) { wait[wait.count - 1] = i } else { wait.append(i) }
        lock.unlock()
        q.async { [self] in flush() }
    }
    /// a finger's move, or a wheel's, that still waits is overtaken by the next of the same
    private static func overtakes(_ a: [String: Any], _ b: [String: Any]) -> Bool {
        if let x = a["ev"] as? [String: Any], let y = b["ev"] as? [String: Any] {
            return x["bend"] != nil && y["bend"] != nil && x["on"] == nil && y["on"] == nil && x["f"] as? String == y["f"] as? String
        }
        if let x = a["wheel"] as? [String: Double], let y = b["wheel"] as? [String: Double] { return Array(x.keys) == Array(y.keys) }
        return false
    }

    private func flush() {
        lock.lock(); let all = wait; wait = []; let base = base; lock.unlock()
        var i = 0
        while i < all.count {
            let a = all[i]
            var o: [String: Any] = ["hand": name, "chain": a.chain, "mpe": a.mpe, "range": a.range]
            if a.body["ev"] == nil {
                o.merge(a.body) { $1 }; i += 1
            } else {
                var evs = [[String: Any]]()
                while i < all.count, var e = all[i].body["ev"] as? [String: Any], all[i].chain == a.chain, all[i].mpe == a.mpe, all[i].range == a.range {
                    if let t = all[i].struck { e["vel"] = strength(t) }
                    evs.append(e); i += 1
                }
                o["ev"] = evs
            }
            _ = PungScheme.call("POST", base + "/keys", json(o))
        }
    }

    private func strength(_ t: Double) -> Int {
        let j = KeyStrike.shared.jolt(at: t), v = feel.loudness(j)
        DispatchQueue.main.async { [self] in
            said = "Loudness \(v)"
            heard(j)
        }
        return v
    }

    func learn(_ on: Bool) { lesson = on ? .soft(5) : .none; softs = []; hards = [] }
    private func heard(_ j: Double) {
        switch lesson {
        case .soft(let n): softs.append(j); lesson = n > 1 ? .soft(n - 1) : .hard(5)
        case .hard(let n) where n > 1: hards.append(j); lesson = .hard(n - 1)
        case .hard:
            hards.append(j)
            guard let f = KeyTouch.learned(soft: softs, hard: hards) else { lesson = .alike; return }
            lock.lock(); feel = f; lock.unlock()
            UserDefaults.standard.set(f.soft, forKey: "pung.playkeys.strike.soft")
            UserDefaults.standard.set(f.hard, forKey: "pung.playkeys.strike.hard")
            taught = true; lesson = .learned
            DispatchQueue.main.asyncAfter(deadline: .now() + 3) { [self] in if lesson == .learned { lesson = .none } }
        default: break
        }
    }

    private func json(_ o: [String: Any]) -> Data { (try? JSONSerialization.data(withJSONObject: o)) ?? Data() }
}

/// a strip beside the keys, a UIKit view so that a hand on it and a hand on the keys never wait for each other
private struct KeysStrip: UIViewRepresentable {
    enum Kind { case bend, mod }
    let kind: Kind
    let hands: KeyHands
    func makeUIView(context: Context) -> Strip { Strip(kind, hands) }
    func updateUIView(_ v: Strip, context: Context) { v.hands = hands; v.setNeedsDisplay() }

    final class Strip: UIView {
        let kind: Kind
        var hands: KeyHands
        private var v = 0.0 // bend: -1 to 1, mod: 0 to 1
        private var grip = 0.0, y0: CGFloat = 0
        init(_ k: Kind, _ h: KeyHands) {
            kind = k; hands = h
            super.init(frame: .zero)
            backgroundColor = .clear; contentMode = .redraw
            isAccessibilityElement = true; accessibilityTraits = .adjustable
            accessibilityLabel = k == .bend ? "Bend" : "Mod wheel"
            accessibilityValue = "0"
        }
        required init?(coder: NSCoder) { fatalError() }
        private var travel: CGFloat { max(1, bounds.height - 22 - 48) }
        private func to(_ x: Double) {
            v = max(kind == .bend ? -1 : 0, min(1, x))
            hands.wheel(kind == .bend ? "bend" : "mod", v)
            accessibilityValue = "\(Int((v * 100).rounded()))"
            setNeedsDisplay()
        }
        // taken where it is: a touch never makes it jump
        override func touchesBegan(_ t: Set<UITouch>, with e: UIEvent?) { y0 = t.first?.location(in: self).y ?? 0; grip = v }
        override func touchesMoved(_ t: Set<UITouch>, with e: UIEvent?) {
            guard let y = t.first?.location(in: self).y else { return }
            to(grip + Double((y0 - y) / travel) * (kind == .bend ? 2 : 1))
        }
        override func touchesEnded(_ t: Set<UITouch>, with e: UIEvent?) { if kind == .bend { to(0) } }
        override func touchesCancelled(_ t: Set<UITouch>, with e: UIEvent?) { if kind == .bend { to(0) } }
        override func accessibilityIncrement() { to(v + 0.1) }
        override func accessibilityDecrement() { to(v - 0.1) }
        override func draw(_ r: CGRect) {
            UIColor(RackLook.fg).withAlphaComponent(0.06).setFill(); UIBezierPath(roundedRect: bounds, cornerRadius: 11).fill()
            let s = NSAttributedString(string: kind == .bend ? "BEND" : "MOD", attributes: [
                .font: UIFont.monospacedSystemFont(ofSize: 11, weight: .medium), .foregroundColor: UIColor(RackLook.muted)])
            s.draw(at: CGPoint(x: bounds.midX - s.size().width / 2, y: 5))
            let part = kind == .bend ? (1 - v) / 2 : 1 - v, y = 22 + CGFloat(part) * travel
            if kind == .mod, v > 0 {
                UIColor(RackLook.sound).withAlphaComponent(0.25).setFill()
                UIBezierPath(roundedRect: CGRect(x: 4, y: y + 22, width: bounds.width - 8, height: bounds.height - y - 26), cornerRadius: 8).fill()
            }
            let cap = UIBezierPath(roundedRect: CGRect(x: 4, y: y + 2, width: bounds.width - 8, height: 42), cornerRadius: 8)
            UIColor(RackLook.panel).setFill(); cap.fill(); UIColor(RackLook.muted).withAlphaComponent(0.6).setStroke(); cap.stroke()
            UIColor(v == 0 ? RackLook.muted : RackLook.sound).setFill()
            UIBezierPath(roundedRect: CGRect(x: 12, y: y + 22, width: bounds.width - 24, height: 2), cornerRadius: 1).fill()
        }
    }
}

/// up; down under a finger; kept down by a draw to the right
enum KeyPedal { case up, down, kept }

/// The pedal: what is let go sounds on while a finger is on it; drawn to the right it stays down, a tap lets it up again.
private struct SustainPad: UIViewRepresentable {
    @Binding var pedal: KeyPedal
    func makeUIView(context: Context) -> Pad { Pad() }
    func updateUIView(_ v: Pad, context: Context) {
        v.pedal = pedal
        v.to = { p in pedal = p }
        v.accessibilityValue = pedal == .kept ? "On" : "Off"
    }

    final class Pad: UIView {
        var pedal = KeyPedal.up, to: (KeyPedal) -> Void = { _ in }
        private var wasKept = false, kept = false
        init() {
            super.init(frame: .zero)
            backgroundColor = .clear
            isAccessibilityElement = true; accessibilityTraits = [.button, .toggleButton]; accessibilityLabel = "Sustain"
            accessibilityHint = "Draw to the right to keep it down"
        }
        required init?(coder: NSCoder) { fatalError() }
        override func touchesBegan(_ t: Set<UITouch>, with e: UIEvent?) { wasKept = pedal == .kept; kept = false; if !wasKept { to(.down) } }
        override func touchesMoved(_ t: Set<UITouch>, with e: UIEvent?) {
            if !wasKept, !kept, let x = t.first?.location(in: self).x, x > bounds.width + 8 { kept = true; to(.kept) }
        }
        override func touchesEnded(_ t: Set<UITouch>, with e: UIEvent?) { if !kept { to(.up) } }
        override func touchesCancelled(_ t: Set<UITouch>, with e: UIEvent?) { if !kept, !wasKept { to(.up) } }
        override func accessibilityActivate() -> Bool { to(pedal == .up ? .kept : .up); return true }
    }
}

/// the keys themselves: a UIKit view, for real multi-touch (SwiftUI's gestures follow one finger)
struct PlayableKeys: UIViewRepresentable {
    let span: KeySpan
    let rows: KeyRows?
    let lit: [Int: UIColor]
    let loud: KeyLoud
    let glide: Bool
    let tune: KeyTune
    let slide: Bool
    let press: Bool
    let way: KeysWay
    let scale: KeyScale
    let change: ((Int) -> Void)?
    let hands: KeyHands

    func makeUIView(context: Context) -> KeysView { KeysView() }
    func updateUIView(_ v: KeysView, context: Context) {
        if v.span != span || v.rows != rows || v.glide != glide || v.slide != slide || v.touch != press || v.way != way || (v.change != nil) != (change != nil) || (way != .off && v.scale != scale) { v.releaseAll() }
        v.way = way; v.scale = scale; v.change = change
        v.span = span; v.rows = rows; v.lit = lit; v.loud = loud; v.glide = glide; v.tune = tune; v.slide = slide; v.touch = press; v.hands = hands
        v.accessibilityValue = lit.isEmpty ? "" : "Sounding " + lit.keys.sorted().map(RackText.note).joined(separator: " ")
        v.setNeedsDisplay()
    }

    final class KeysView: UIView {
        var span = KeySpan(from: 60, whites: 8) { didSet { if span != oldValue { place() } } }
        var way = KeysWay.off { didSet { if way != oldValue { place() } } }
        var scale = KeyScale(root: 0, mask: 0xfff) { didSet { if scale != oldValue { place() } } }
        var change: ((Int) -> Void)?
        /// rows of pads in place of the keys. A pad is known by its place, 1000 and on (a note may lie on two of them); a key
        /// by its note
        var rows: KeyRows? { didSet { if rows != oldValue { place() } } }
        private struct PadKey { let note: Int, row: Int, rect: CGRect }
        private var pads = [PadKey](), padSize = CGSize.zero
        /// the keys by how they lie: the wide ones and the black ones on them; all of them from left to right, with their middles
        private var rects = [Int: CGRect](), whites = [Int](), blacks = [Int](), across = [Int](), mids = [Double]()
        var lit = [Int: UIColor]()
        var loud = KeyLoud.fixed, glide = false, tune = KeyTune.soft, slide = false, touch = false
        var hands: KeyHands?
        private struct Finger { var key: Int; let note: Int; var id: String; var at: CGPoint; let y0: CGFloat; var size: Double; var g: KeyGlide; var p = KeyPress(); var bend = 0.0, sl = 64, pr = 0 }
        private var down = [ObjectIdentifier: Finger]()
        private var count_ = 0
        private var link: CADisplayLink?, last = 0.0, told = 0.0
        /// something of a finger is followed after its touch
        private var follows: Bool { glide || slide || touch }

        override init(frame: CGRect) {
            super.init(frame: frame)
            isMultipleTouchEnabled = true
            backgroundColor = .clear
            contentMode = .redraw
            isAccessibilityElement = true
            accessibilityLabel = "Keyboard"
            registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (v: KeysView, _) in v.setNeedsDisplay() }
            accessibilityTraits = .allowsDirectInteraction   // (VoiceOver lets a finger play it)
        }
        required init?(coder: NSCoder) { fatalError() }

        /// where every key lies, worked out once for a size and a range
        private func place() {
            pads = []
            if let rows, bounds.width > 0 {
                let n = CGFloat(rows.notes.map(\.count).max() ?? 1), k = CGFloat(rows.notes.count)
                padSize = CGSize(width: bounds.width / n, height: bounds.height / k)
                for (i, line) in rows.notes.enumerated() {
                    for (c, m) in line.enumerated() {
                        pads.append(PadKey(note: m, row: i, rect: CGRect(x: CGFloat(c) * padSize.width, y: bounds.height - CGFloat(i + 1) * padSize.height, width: padSize.width, height: padSize.height)))
                    }
                }
                return
            }
            let only = way == .only
            whites = span.keys.filter { only ? scale.has($0) : !KeySpan.black($0) }; blacks = only ? [] : span.keys.filter { KeySpan.black($0) }
            across = only ? whites : Array(span.keys)
            let w = bounds.width / CGFloat(max(1, whites.count)), h = bounds.height
            rects = [:]
            for (i, m) in whites.enumerated() { rects[m] = CGRect(x: CGFloat(i) * w, y: 0, width: w, height: h) }
            for m in blacks { if let r = rects[m - 1] { rects[m] = CGRect(x: r.maxX - w * 0.3, y: 0, width: w * 0.6, height: h * 0.58) } }
            mids = across.map { Double(rect($0).midX) }
        }
        override func layoutSubviews() { super.layoutSubviews(); place(); setNeedsDisplay() }
        private func rect(_ m: Int) -> CGRect { m >= 1000 ? (m - 1000 < pads.count ? pads[m - 1000].rect : .null) : rects[m] ?? .null }
        private func note(_ m: Int) -> Int { m >= 1000 ? (m - 1000 < pads.count ? pads[m - 1000].note : 60) : m }

        private func key(at p: CGPoint) -> Int? {
            if rows != nil { return pads.firstIndex { $0.rect.contains(p) }.map { $0 + 1000 } }
            return blacks.first { rect($0).contains(p) } ?? whites.first { rect($0).contains(p) }
        }

        override func draw(_ r: CGRect) {
            let held = Set(down.values.map { glide ? Int((Double($0.note) + $0.bend).rounded()) : $0.note })
            let shown = way == .light || way == .correct, spelled = way == .off ? RackText.noteNames : scale.spelling
            let warm = UIColor(red: 0.95, green: 0.84, blue: 0.72, alpha: 1), tint = UIColor(red: 0.99, green: 0.955, blue: 0.91, alpha: 1)
            // (pads are a surface, not a piano: in the dark look they are dark)
            func look(_ light: UIColor, _ r: CGFloat, _ g: CGFloat, _ b: CGFloat) -> UIColor { traitCollection.userInterfaceStyle == .dark ? UIColor(red: r, green: g, blue: b, alpha: 1) : light }
            let padIn = look(UIColor(white: 0.97, alpha: 1), 0.20, 0.21, 0.23), padOut = look(UIColor(white: 0.84, alpha: 1), 0.105, 0.11, 0.12)
            let padTint = look(tint, 0.27, 0.215, 0.165), padRoot = look(warm, 0.56, 0.30, 0.09), padLine = look(UIColor(white: 0.72, alpha: 1), 0.32, 0.33, 0.35)
            let padWord = look(UIColor(white: 0.3, alpha: 1), 0.90, 0.90, 0.90)
            for (i, p) in pads.enumerated() {
                let m = p.note, k = p.rect.insetBy(dx: 2.5, dy: 2.5), path = UIBezierPath(roundedRect: k, cornerRadius: 9)
                let mine = down.values.contains { $0.key == i + 1000 }, root = way == .off ? m % 12 == 0 : (m - scale.root) % 12 == 0
                let ground = root ? padRoot : shown ? (scale.has(m) ? padTint : padOut) : way == .off && KeySpan.black(m) ? padOut : padIn
                (held.contains(m) ? UIColor(RackLook.soundBack) : lit[m] ?? ground).setFill(); path.fill()
                (mine ? UIColor(RackLook.sound) : padLine).setStroke(); path.lineWidth = mine ? 3 : 1; path.stroke()
                let s = NSAttributedString(string: spelled[m % 12] + (root ? String(m / 12 - 2) : ""), attributes: [
                    .font: UIFont.monospacedSystemFont(ofSize: 13, weight: root ? .semibold : .regular),
                    .foregroundColor: held.contains(m) ? UIColor(RackLook.fg) : lit[m] != nil ? UIColor.white : padWord])
                s.draw(at: CGPoint(x: k.minX + 9, y: k.maxY - s.size().height - 6))
            }
            if rows != nil { return }
            for m in whites {
                let k = rect(m).insetBy(dx: 1, dy: 0)
                let path = UIBezierPath(roundedRect: k, byRoundingCorners: [.bottomLeft, .bottomRight], cornerRadii: CGSize(width: 7, height: 7))
                (held.contains(m) ? UIColor(RackLook.soundBack) : (lit[m] ?? (way != .off && (m - scale.root) % 12 == 0 ? warm : !shown ? UIColor(white: 0.97, alpha: 1) : scale.has(m) ? tint : UIColor(white: 0.86, alpha: 1)))).setFill()
                path.fill()
                UIColor(white: 0.72, alpha: 1).setStroke(); path.lineWidth = 1; path.stroke()
                if m % 12 == 0 || k.width > 40 {
                    let s = NSAttributedString(string: spelled[m % 12] + (m % 12 == 0 || (way == .only && (m - scale.root) % 12 == 0) ? String(m / 12 - 2) : ""), attributes: [
                        .font: UIFont.monospacedSystemFont(ofSize: way == .only ? 14 : 11, weight: .regular), .foregroundColor: held.contains(m) || lit[m] == nil ? UIColor(white: 0.35, alpha: 1) : UIColor.white])
                    let z = s.size()
                    s.draw(at: CGPoint(x: k.midX - z.width / 2, y: k.maxY - z.height - 6))
                }
            }
            for m in blacks {
                let k = rect(m)
                let path = UIBezierPath(roundedRect: k, byRoundingCorners: [.bottomLeft, .bottomRight], cornerRadii: CGSize(width: 4, height: 4))
                (held.contains(m) ? UIColor(RackLook.sound) : (lit[m] ?? (!shown ? UIColor(white: 0.09, alpha: 1) : (m - scale.root) % 12 == 0 ? UIColor(RackLook.sound) : scale.has(m) ? UIColor(red: 0.36, green: 0.21, blue: 0.08, alpha: 1) : UIColor(white: 0.42, alpha: 1)))).setFill()
                path.fill()
            }
        }

        /// a place along the keyboard in semitones: the middle of each key is its note, between them it runs evenly
        private func pitch(_ x: CGFloat, _ key: Int) -> Double {
            if key >= 1000, key - 1000 < pads.count, let line = rows?.notes[pads[key - 1000].row] { // along the row it landed in
                let c = Double(x / max(1, padSize.width)) - 0.5, i = max(0, min(line.count - 2, Int(c.rounded(.down))))
                guard line.count > 1 else { return Double(line.first ?? 60) }
                return max(Double(line[0]), min(Double(line[line.count - 1]), Double(line[i]) + (c - Double(i)) * Double(line[i + 1] - line[i])))
            }
            let x = Double(x)
            guard let hi = mids.firstIndex(where: { $0 >= x }) else { return Double(across.last ?? 60) }
            if hi == 0 { return Double(across.first ?? 60) }
            return Double(across[hi - 1]) + Double(across[hi] - across[hi - 1]) * (x - mids[hi - 1]) / (mids[hi] - mids[hi - 1])
        }

        /// 1 to 127, and what it was made of
        private func strength(_ t: UITouch, _ m: Int) -> Int {
            switch loud {
            case .fixed: return 100
            case .strike: return 64 // (the strike's own comes a moment later: KeyHands)
            case .place:
                let r = rect(m), y = max(0, min(1, (t.location(in: self).y - r.minY) / max(1, r.height)))
                let v = 24 + Int(103 * y)
                hands?.say("Loudness \(v)"); return v
            case .touch:
                // a light fingertip is about 10 points across its radius here, a flat finger 45 and more
                let v = max(20, min(127, 20 + Int((t.majorRadius - 10) / 35 * 107)))
                hands?.say("Loudness \(v) · touch \(Int(t.majorRadius))"); return v
            }
        }

        /// how much a touch presses, 0 to 1 for a Pencil (it feels force), else the finger's radius in points
        private func size(_ t: UITouch) -> Double {
            t.type == .pencil ? KeyPress.pencil + Double(t.force / max(1, t.maximumPossibleForce)) : Double(t.majorRadius)
        }
        /// what is sent of a finger: its slide and pressure only while they are played
        private func finger(_ f: Finger, _ more: [String: Any]) -> [String: Any] {
            var e = more; e["f"] = f.id
            if slide { e["slide"] = f.sl }
            if touch { e["press"] = f.pr }
            return e
        }

        /// the note a key plays
        private func plays(_ m: Int) -> Int { way == .correct ? scale.nearest(note(m)) : note(m) }

        private func press(_ t: UITouch, _ m: Int) {
            count_ += 1
            let at = t.location(in: self), n = plays(m)
            let f = Finger(key: m, note: n, id: "\(count_)", at: at, y0: at.y, size: size(t), g: KeyGlide(note: n, at: pitch(at.x, m)))
            down[ObjectIdentifier(t)] = f
            hands?.send(finger(f, ["note": n, "vel": strength(t, m), "on": true]), struck: loud == .strike ? t.timestamp : nil)
        }
        private func lift(_ t: UITouch) {
            if let f = down.removeValue(forKey: ObjectIdentifier(t)) { hands?.send(["f": f.id, "off": true]) }
        }

        private func set(_ t: UITouch, to m: Int?) {
            if let change { if t.phase == .began, let m { change(note(m)) }; return }
            let was = down[ObjectIdentifier(t)], going = t.phase == .moved || t.phase == .stationary
            if was != nil, going { // (what follows from it is played by the display's clock: tick)
                down[ObjectIdentifier(t)]?.at = t.location(in: self)
                down[ObjectIdentifier(t)]?.size = size(t)
                if glide { return }
                // a slide may leave the keys above or below: the finger stays on the key it plays
                if slide, rows != nil || m == nil || abs((m ?? 0) - (was?.key ?? 0)) < 2, let k = was?.key, rect(k).insetBy(dx: -2, dy: -10_000).contains(t.location(in: self)) { return }
            }
            if was?.key == m { return }
            if let was, let m, was.note == plays(m) { down[ObjectIdentifier(t)]?.key = m; return } // (another key, the same note: it goes on)
            lift(t)
            if let m { press(t, m) }
            run()
            setNeedsDisplay()
        }

        /// while fingers glide: their pitch, as often as the display draws
        private func run() {
            if follows, !down.isEmpty {
                if link == nil {
                    last = CACurrentMediaTime()
                    link = CADisplayLink(target: self, selector: #selector(tick))
                    link?.add(to: .main, forMode: .common)
                }
            } else { link?.invalidate(); link = nil }
        }
        @objc private func tick() {
            let now = CACurrentMediaTime(), dt = min(0.1, now - last); last = now
            for (id, var f) in down {
                var b = 0.0
                if glide {
                    b = f.g.step(at: pitch(f.at.x, f.key), dt: dt, tune: tune, scale: way == .correct || way == .only ? scale : nil)
                    if hands?.single != true { b = max(-2, min(2, b)) }
                }
                let sl = slide ? KeySlide.value(from: Double(f.y0), to: Double(f.at.y), height: Double(rows == nil ? bounds.height : padSize.height * 2.6)) : f.sl
                let pr = touch ? Int((127 * f.p.step(size: f.size, dt: dt)).rounded()) : f.pr
                if abs(b - f.bend) > 0.004 || sl != f.sl || pr != f.pr {
                    f.bend = b; f.sl = sl; f.pr = pr
                    hands?.send(finger(f, ["bend": b]))
                    if slide || touch, now - told > 0.1 { // (ten times a second is enough to read)
                        told = now
                        hands?.say([slide ? "Slide \(sl)" : nil, touch ? "Pressure \(pr)" : nil].compactMap { $0 }.joined(separator: " · "))
                    }
                }
                down[id] = f
            }
            setNeedsDisplay()
        }

        func releaseAll() {
            for f in down.values { hands?.send(["f": f.id, "off": true]) }
            down.removeAll(); run()
        }
        override func willMove(toWindow w: UIWindow?) { super.willMove(toWindow: w); if w == nil { releaseAll() } }

        override func touchesBegan(_ ts: Set<UITouch>, with e: UIEvent?) { for t in ts { set(t, to: key(at: t.location(in: self))) } }
        override func touchesMoved(_ ts: Set<UITouch>, with e: UIEvent?) { for t in ts { set(t, to: key(at: t.location(in: self))) } }
        override func touchesEnded(_ ts: Set<UITouch>, with e: UIEvent?) { for t in ts { set(t, to: nil) } }
        override func touchesCancelled(_ ts: Set<UITouch>, with e: UIEvent?) { for t in ts { set(t, to: nil) } }
    }
}
