// The Rack overview on an iPad (the owner chose "Units" from the mockups of 2026-12-20, and that it replaces the Mixer and
// is where the Rack opens: https://claude.ai/artifact/FhM8Temdsd3nL1ewQ1WrT4). Every chain at once, while you play: each
// one a unit in the rack, read left to right as the sound flows (which keys reach it, MIDI FX, the Sound with its own
// screen, Audio FX, then what leaves it: meter, level, mute, solo). The master is in the bar, always. Auto density picks
// the largest size at which every chain fits the window the host gives: four large units show each instrument's face,
// sixteen still fit at one line each, 44 points high. Everything moving comes from Pung (RackStore: the meters, the keys
// each chain holds), nothing is made up here.
import SwiftUI
import UIKit

enum RackDensity: String, CaseIterable, Identifiable {
    case auto = "Auto", large = "Large", medium = "Medium", small = "Small", compact = "One line"
    var id: String { rawValue }
    var short: String { switch self { case .auto: "Auto"; case .large: "L"; case .medium: "M"; case .small: "S"; case .compact: "1" } }
}

/// how a unit is laid out, by the height it is given: two rows with the instrument's picture large (tall), one row
/// (large), one row with a smaller picture (medium), two lines (double), one line (single)
enum RackUnitLayout { case tall, large, medium, double, single }

// ---- the bar ------------------------------------------------------------------------------------------------------

/// the Rack's bar: its name, Rack | Keys | Chain, the density, the tempo, the master (its meter and level, a press for
/// its controls) and + Chain. The same in the app and in a host's window.
/// The compact bar's four parts (its name, the views, the tools, Save and + Chain): in one line where they fit; else the name
/// with Save and + Chain above, the views with the tools below. The views give way first.
private struct BarWrap: Layout {
    private let gap: CGFloat = 8
    private func sizes(_ v: Subviews) -> [CGSize] { v.map { $0.sizeThatFits(.unspecified) } }
    private func one(_ w: CGFloat, _ z: [CGSize]) -> Bool { z.reduce(0) { $0 + $1.width } + gap * 5 <= w }
    func sizeThatFits(proposal p: ProposedViewSize, subviews v: Subviews, cache: inout ()) -> CGSize {
        let z = sizes(v), w = p.width ?? z.reduce(0) { $0 + $1.width } + gap * 5
        let h = one(w, z) ? z.map(\.height).max() ?? 0 : max(z[0].height, z[3].height) + 6 + max(z[1].height, z[2].height)
        return CGSize(width: w, height: h)
    }
    func placeSubviews(in b: CGRect, proposal: ProposedViewSize, subviews v: Subviews, cache: inout ()) {
        let z = sizes(v)
        func put(_ i: Int, _ x: CGFloat, _ y: CGFloat, _ w: CGFloat) { v[i].place(at: CGPoint(x: x, y: y), anchor: .leading, proposal: ProposedViewSize(width: w, height: z[i].height)) }
        if one(b.width, z) {
            let right = b.maxX - z[3].width, tools = right - gap - z[2].width, free = tools - (b.minX + z[0].width)
            put(0, b.minX, b.midY, z[0].width)
            put(1, b.minX + z[0].width + max(gap, (free - z[1].width) / 2), b.midY, z[1].width)
            put(2, tools, b.midY, z[2].width); put(3, right, b.midY, z[3].width)
        } else {
            let h = max(z[0].height, z[3].height), y = b.minY + h / 2, y2 = b.minY + h + 6 + max(z[1].height, z[2].height) / 2
            put(0, b.minX, y, max(60, b.width - z[3].width - gap)); put(3, b.maxX - z[3].width, y, z[3].width)
            put(1, b.minX, y2, max(150, min(z[1].width, b.width - z[2].width - gap))); put(2, b.maxX - z[2].width, y2, z[2].width)
        }
    }
}

struct RackBar: View {
    let store: RackStore
    @Binding var mode: RackScreen.Mode
    @Binding var density: RackDensity
    var add: () -> Void
    /// the rack kept as the stack it is, under a name (RackScreen asks it)
    var keep: () -> Void = {}
    /// the docked keyboard shown or folded (nil: Keys, which has its own)
    var playKeys: Binding<Bool>? = nil
    @State private var masterOpen = false


    // wide where it fits, compact where it does not (beside the open sections, in a host's small window): SwiftUI tries the
    // wide bar first and takes the compact one when the wide one's own size would leave the room it is given. Until build
    // 10 the bar measured its own width, which grew past the window once it believed it was wide, and so stayed wide: the
    // title squeezed to nothing, Save broken as "Sav / e", + Chain out of the window
    var body: some View {
        ViewThatFits(in: .horizontal) {
            bar(wide: true)
            // the compact one takes two lines where one is too short (an iPad mini upright beside the open sections: + Chain
            // lay out of the window until 2026-12-27). One view that wraps, not a third to choose: its words stay the same
            // ones while the type grows, or Apple's audit finds them gone
            BarWrap {
                HStack(spacing: 8) { heading(wide: false) } // (with Pung's mark before it in a host)
                views(wide: false)
                HStack(spacing: 4) { tools(wide: false) }
                HStack(spacing: 8) { panicButton(wide: false); saveButton(wide: false); chainButton }
            }
        }
        .padding(.horizontal, 16).padding(.vertical, 8)
        .frame(minHeight: 56)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RackLook.panel)
        .overlay(alignment: .bottom) { RackLook.line.frame(height: 1) }
    }

    private func bar(wide: Bool) -> some View {
        HStack(spacing: wide ? 12 : 8) {
            heading(wide: wide)
            Spacer(minLength: 8)
            views(wide: wide)
            Spacer(minLength: 8)
            tools(wide: wide)
            panicButton(wide: wide)
            saveButton(wide: wide)
            chainButton
        }
    }

    @ViewBuilder private func heading(wide: Bool) -> some View {
            // in a host's window the mark heads the bar, quiet (the app's rail has it there): its dot turns with the level
            // and rides while the Rack works; no ride, no welcome (the mockups' "In a host")
            if store.base != "/api/rack" { BarMark(store: store, size: wide ? 30 : 26) }
            VStack(alignment: .leading, spacing: 1) {
                // (never cut: a short name is never squeezed, a long one takes a second line)
                let name = store.doc?.name.flatMap { $0.isEmpty ? nil : $0 } ?? "Pung Rack"
                Text(name)
                    .font(wide ? .title3.weight(.heavy) : .headline.weight(.heavy))
                    .lineLimit(name.count > 16 ? 2 : 1)
                    .fixedSize(horizontal: name.count <= 16, vertical: true)
                if wide {
                    Text(count).font(.caption.monospaced()).foregroundStyle(RackLook.muted).fixedSize()
                }
            }
            .frame(minWidth: 110, alignment: .leading)
            // (the name and how many chains, said at any width: the count shows only where there is room)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(store.doc?.name.flatMap { $0.isEmpty ? nil : $0 } ?? "Pung Rack")
            .accessibilityValue(count)   // (what shows is the label; the count is said as its value, at any width)
            .accessibilityAddTraits(.isHeader)
            .accessibilityIdentifier("rack.title")
    }

    private func views(wide: Bool) -> some View {
            Picker("View", selection: $mode) {
                ForEach(RackScreen.Mode.allCases, id: \.self) { Text($0.rawValue).tag($0) }
            }
            .pickerStyle(.segmented).frame(minWidth: wide ? 260 : 150, idealWidth: wide ? 260 : 196, maxWidth: wide ? 260 : 196)
            .accessibilityIdentifier("rack.view")
    }

    @ViewBuilder private func tools(wide: Bool) -> some View {
            if mode == .rack { DensityMenu(density: density, wide: wide, choose: { density = $0 }).equatable() }
            if wide, let t = store.doc?.tempo {
                Text(String(format: "%.0f BPM", t)).font(.caption.monospaced()).foregroundStyle(RackLook.muted).fixedSize()
            }
            // (the meter shows, the words are the button: Apple's audit took the meter's pale track for the button's ink)
            HStack(spacing: 8) {
                if wide { Text("MASTER").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.muted).accessibilityHidden(true) }
                if wide {   // (compact: the dB control alone)
                    BarMasterMeter(store: store).frame(width: 110)
                        .frame(minHeight: 44).contentShape(Rectangle()).onTapGesture { masterOpen = true }
                }
            }
            Button { masterOpen = true } label: {
                Text(RackText.db(store.doc?.master?.gainDb ?? 0)).font(.caption.monospaced()).fixedSize()
                    .frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Master, level \(RackText.db(store.doc?.master?.gainDb ?? 0))")
            .accessibilityHint("Its level and limiter")
            .popover(isPresented: $masterOpen) {
                if let m = store.doc?.master {
                    MasterRow(store: store, master: m, level: store.masterLevel).padding(20).frame(minWidth: 560)
                }
            }
            RackSteps(undo: store.doc?.undo ?? "", redo: store.doc?.redo ?? "", wide: wide) { f in Task { await store.step(forward: f) } }.equatable()
            if let pk = playKeys {
                Button { withAnimation(.snappy(duration: 0.25)) { pk.wrappedValue.toggle() } } label: {
                    Image(systemName: "pianokeys").font(.subheadline.weight(.semibold)).frame(minWidth: 44, minHeight: 36)
                }
                .buttonStyle(.bordered).tint(pk.wrappedValue ? RackLook.sound : RackLook.fg)
                .accessibilityLabel(pk.wrappedValue ? "Hide the keyboard" : "Show the keyboard")
                .accessibilityAddTraits(pk.wrappedValue ? .isSelected : [])
                .accessibilityIdentifier("rack.playkeys.toggle")
                .keyboardShortcut("k", modifiers: [.command, .option])
            }
    }

    /// every note off, whoever struck it (the owner, 2026-12-29: "We also need a panic button"); the Mac's word for it
    @ViewBuilder private func panicButton(wide: Bool) -> some View {
            if wide {
                Button { Task { await store.panic() } } label: {
                    Text("Panic").font(.subheadline.weight(.semibold)).fixedSize().frame(minWidth: 44, minHeight: 36)
                }
                .buttonStyle(.bordered).tint(RackLook.fg).modifier(PanicWords())
            } else {   // (as narrow as Undo: in a host's window of 430 points a wide one pushed the size menu onto "Chain")
                Button { Task { await store.panic() } } label: {
                    Image(systemName: "exclamationmark.octagon").font(.body.weight(.semibold)).foregroundStyle(RackLook.fg)
                        .frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
                }
                .buttonStyle(.plain).modifier(PanicWords())
            }
    }

    private struct PanicWords: ViewModifier {
        func body(content: Content) -> some View {
            content
            .accessibilityLabel("Panic")
            .accessibilityHint("Every note off, on every chain")
            .accessibilityIdentifier("rack.panic")
            .keyboardShortcut(".", modifiers: .command)
        }
    }

    private func saveButton(wide: Bool) -> some View {
            Button(action: keep) {
                Group {   // (the words where there is room: a host's small window keeps the symbol, the label is VoiceOver's)
                    if wide { Label("Save", systemImage: "square.and.arrow.down").labelStyle(.titleAndIcon) }
                    else { Image(systemName: "square.and.arrow.down") }
                }.font(.subheadline.weight(.semibold)).fixedSize()
                    .frame(minWidth: 44, minHeight: 36)
            }
            .buttonStyle(.bordered).tint(RackLook.fg)
            .accessibilityLabel("Save the rack")
            .accessibilityHint("Keeps it as a stack, here and on your other Pungs")
            .accessibilityIdentifier("rack.keep")
            .keyboardShortcut("s", modifiers: .command)
    }

    private var chainButton: some View {
            Button(action: add) {
                Label("Chain", systemImage: "plus").labelStyle(.titleAndIcon).font(.subheadline.weight(.semibold))
                    .fixedSize()   // (whole, always: beside the open sections the bar is tight, and it broke as "Chai / n")
                    .frame(minHeight: 36)
            }
            .buttonStyle(.borderedProminent).tint(RackLook.sound).foregroundStyle(RackLook.onSound)
            .accessibilityLabel("New chain")
            .keyboardShortcut("n", modifiers: .command)
    }

    private var count: String {
        let n = store.chains.count
        return "\(n) chain\(n == 1 ? "" : "s")"
    }
}

/// a chain's path where it is longer than its place: it scrolls sideways (the owner, 2026-12-20: "if a device chain is
/// extending beyond the screen estate available the chain must come scrollable"), the chain's name and its level,
/// M, S and the way in staying where they are. Where it fits it stands still (no bounce); where it does not, the edge

// ---- what moves in the bar, each a view of its own (the owner, build 11: "I have to click the size I want a couple of
// times until it works"): the bar read the master level, ten times a second, so the whole bar was made again ten times
// a second and the open size menu with it, and a press that landed while it was being made again was lost. Only these
// read what moves now; the bar is made again when the rack changes, and the size menu only when the size does.

/// the size of the units: a menu that is made again only when its own facts change
struct DensityMenu: View, Equatable {
    let density: RackDensity
    let wide: Bool
    let choose: (RackDensity) -> Void
    static func == (a: Self, b: Self) -> Bool { a.density == b.density && a.wide == b.wide }

    var body: some View {
        Menu {
            Picker("Density", selection: Binding(get: { density }, set: { choose($0) })) {
                ForEach(RackDensity.allCases) { Text($0.rawValue).tag($0) }
            }
        } label: {
            Group {   // (its word where there is room; the symbol alone beside the open sections)
                if wide { Label(density.short, systemImage: "rectangle.grid.1x2").labelStyle(.titleAndIcon) }
                else { Image(systemName: "rectangle.grid.1x2") }
            }
            .font(.subheadline.weight(.semibold)).fixedSize().frame(minWidth: 44, minHeight: 44)
        }
        .accessibilityLabel("Density")
        .accessibilityValue(density.rawValue)
        .accessibilityIdentifier("rack.density")
    }
}

/// one step back in the rack, and forward again: chains and devices added, removed, moved, their zones and levels. Two arrows
/// where there is room; beside the open sections one, with the way forward on a long press
struct RackSteps: View, Equatable {
    let undo: String
    let redo: String
    let wide: Bool
    let go: (Bool) -> Void
    static func == (a: Self, b: Self) -> Bool { a.undo == b.undo && a.redo == b.redo && a.wide == b.wide }

    private func arrow(_ name: String) -> some View {
        Image(systemName: name).font(.subheadline.weight(.semibold)).frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
    }

    var body: some View {
        if wide {
            HStack(spacing: 0) {
                Button { go(false) } label: { arrow("arrow.uturn.backward") }
                    .disabled(undo.isEmpty).accessibilityLabel(undo.isEmpty ? "Undo" : "Undo \(undo)").accessibilityIdentifier("rack.undo")
                Button { go(true) } label: { arrow("arrow.uturn.forward") }
                    .disabled(redo.isEmpty).accessibilityLabel(redo.isEmpty ? "Redo" : "Redo \(redo)").accessibilityIdentifier("rack.redo")
            }
            .buttonStyle(.plain)
        } else {
            Menu {
                if !undo.isEmpty { Button("Undo \(undo)") { go(false) } }
                if !redo.isEmpty { Button("Redo \(redo)") { go(true) } }
            } label: { arrow(undo.isEmpty && !redo.isEmpty ? "arrow.uturn.forward" : "arrow.uturn.backward") } primaryAction: { go(undo.isEmpty) }
                .disabled(undo.isEmpty && redo.isEmpty)
                .accessibilityLabel(undo.isEmpty ? (redo.isEmpty ? "Undo" : "Redo \(redo)") : "Undo \(undo)").accessibilityIdentifier("rack.undo")
        }
    }
}

/// the master's meter in the bar: it alone reads the level
struct BarMasterMeter: View {
    let store: RackStore
    var body: some View { RackHMeter(level: store.masterLevel) }
}

/// the mark heading the bar in a host: it alone reads the level and whether the Rack works
struct BarMark: View {
    let store: RackStore
    let size: CGFloat
    var body: some View { PungMark(size: size, turn: store.masterLevel.squareRoot(), working: store.doing != nil) }
}

/// with more behind it fades, so a player sees there is more
struct RackPathScroller<Content: View>: View {
    @ViewBuilder var content: () -> Content
    @State private var inner: CGFloat = 0
    @State private var outer: CGFloat = 0
    @State private var offset: CGFloat = 0

    private var overflows: Bool { inner > outer + 1 }

    var body: some View {
        ScrollView(.horizontal) {
            // (offered the place there is: the Sound's picture gives way first, as it always has, and only what does not
            // fit even then scrolls; a scroll view alone would let the picture take its whole width and scroll every chain)
            RackFitWidth(width: outer) { content() }
                .background(GeometryReader { g in
                    Color.clear
                        .onAppear { inner = g.size.width }
                        .onChange(of: g.size.width) { _, w in inner = w }
                        .preference(key: RackPathOffset.self, value: -g.frame(in: .named("path")).minX)
                })
        }
        .coordinateSpace(name: "path")
        // (no container of its own: the path's devices and its places to add stay where they were for VoiceOver, Voice
        // Control and a test, scrolled or not; as a container the unit's "Add an Audio FX to …" could no longer be found)
        .scrollBounceBehavior(.basedOnSize, axes: .horizontal)
        .scrollIndicators(overflows ? .visible : .hidden)
        .onPreferenceChange(RackPathOffset.self) { offset = $0 }
        .background(GeometryReader { g in
            Color.clear.onAppear { outer = g.size.width }.onChange(of: g.size.width) { _, w in outer = w }
        })
        .mask {
            HStack(spacing: 0) {
                LinearGradient(colors: [.clear, .black], startPoint: .leading, endPoint: .trailing)
                    .frame(width: overflows && offset > 2 ? 24 : 0)
                Color.black
                LinearGradient(colors: [.black, .clear], startPoint: .leading, endPoint: .trailing)
                    .frame(width: overflows && offset < inner - outer - 2 ? 24 : 0)
            }
        }
        .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading)
    }
}

/// lays its one child out at the given width, and takes more only when the child cannot be narrower (its smallest
/// parts' sum)
private struct RackFitWidth: Layout {
    var width: CGFloat
    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        guard let c = subviews.first else { return .zero }
        let w = width > 0 ? width : (proposal.width ?? 0)
        let s = c.sizeThatFits(ProposedViewSize(width: w, height: proposal.height))
        return CGSize(width: max(s.width, w), height: s.height)
    }
    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        subviews.first?.place(at: bounds.origin, proposal: ProposedViewSize(width: bounds.width, height: bounds.height))
    }
}

private struct RackPathOffset: PreferenceKey {
    static let defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) { value = nextValue() }
}

/// a level meter lying down: the master in the bar, a compact unit's
struct RackHMeter: View {
    let level: Double
    var body: some View {
        GeometryReader { g in
            let v = CGFloat(min(1, sqrt(max(0, level))))
            ZStack(alignment: .leading) {
                Capsule().fill(RackLook.line.opacity(0.6))
                Capsule().fill(v > 0.94 ? RackLook.hot : RackLook.live).frame(width: g.size.width * v)
            }
        }
        .frame(height: 5)
        .animation(.linear(duration: 0.08), value: level)
        .accessibilityHidden(true)
    }
}

// ---- the overview ---------------------------------------------------------------------------------------------------

struct RackOverview: View {
    let store: RackStore
    @Binding var density: RackDensity
    /// into a chain (the chain view)
    var open: (Int) -> Void
    var adding: (AddTarget) -> Void
    var settings: (RackChain) -> Void
    @State private var targeted: Int?
    @State private var pinched = false

    var body: some View {
        GeometryReader { g in
            let narrow = g.size.width < 900
            let (d, h) = plan(height: g.size.height, narrow: narrow)
            if store.chains.isEmpty || (store.chains.count == 1 && store.chains[0].devices.isEmpty) {
                RackEmpty(store: store, chain: store.chains.first, adding: adding)
            } else {
                ScrollViewReader { proxy in
                    ScrollView {
                        VStack(spacing: gap(d)) {   // (sixteen at most: every unit made, measured at any type size)
                            ForEach(Array(store.chains.enumerated()), id: \.element.id) { i, c in
                                RackUnit(store: store, chain: c, index: i, layout: d, height: h, narrow: narrow,
                                         selected: store.selection == c.id, targeted: targeted == c.id,
                                         open: { open(c.id) }, adding: adding, settings: { settings(c) })
                                    .id(c.id)
                                    .draggable(RackUnitDrag.say(c.id)) {
                                        Text(c.name).font(.headline).padding(12)
                                            .background(RackLook.panel, in: RoundedRectangle(cornerRadius: 10))
                                    }
                                    .dropDestination(for: String.self) { items, _ in
                                        guard let from = items.first.flatMap(RackUnitDrag.read), from != c.id else { return false }
                                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                        Task { await store.move(chain: from, to: i) }
                                        return true
                                    } isTargeted: { on in
                                        if on { UISelectionFeedbackGenerator().selectionChanged() }
                                        targeted = on ? c.id : (targeted == c.id ? nil : targeted)
                                    }
                            }
                        }
                        .padding(.horizontal, 16).padding(.vertical, Self.pad)
                    }
                    .onChange(of: store.selection) { _, id in
                        if let id { withAnimation(.easeOut(duration: 0.2)) { proxy.scrollTo(id) } }
                    }
                }
                // a pinch is the density: out for larger units, in for smaller ones, each pinch one step
                .simultaneousGesture(MagnifyGesture(minimumScaleDelta: 0.12).onChanged { v in
                    guard !pinched else { return }
                    if v.magnification > 1.18 { step(bigger: true, from: d); pinched = true }
                    if v.magnification < 0.85 { step(bigger: false, from: d); pinched = true }
                }.onEnded { _ in pinched = false })
            }
        }
        .background(RackLook.ground)
    }

    static let pad: CGFloat = 12

    /// Auto: the largest layout at which every chain fits the height the window gives, each unit as high as its share
    /// (up to what that layout can use: units fill the window, a few chains do not stretch into empty boxes). A size
    /// chosen by hand stands, and scrolls where it must.
    private func plan(height: CGFloat, narrow: Bool) -> (RackUnitLayout, CGFloat) {
        switch density {
        case .large: return narrow ? (.tall, 260) : (.large, 166)
        case .medium: return (.medium, 96)
        case .small: return (.double, 64)
        case .compact: return (.single, 44)
        case .auto: break
        }
        let n = CGFloat(max(1, store.chains.count)), room = height - 2 * Self.pad
        func share(_ layout: RackUnitLayout) -> CGFloat { (room - (n - 1) * gap(layout)) / n }
        if share(.tall) >= 230 { return (.tall, min(share(.tall), 320)) }
        if !narrow && share(.large) >= 150 { return (.large, min(share(.large), 200)) }
        if share(.medium) >= 80 { return (.medium, min(share(.medium), 140)) }
        if share(.double) >= 56 { return (.double, min(share(.double), 76)) }
        return (.single, 44)
    }

    private func gap(_ d: RackUnitLayout) -> CGFloat {
        switch d { case .single: 0; case .double: 4; case .medium: 6; default: 8 }
    }

    private func step(bigger: Bool, from d: RackUnitLayout) {
        let order: [RackDensity] = [.compact, .small, .medium, .large]
        let now: RackDensity = { switch d { case .single: .compact; case .double: .small; case .medium: .medium; default: .large } }()
        guard let i = order.firstIndex(of: now) else { return }
        let j = max(0, min(order.count - 1, i + (bigger ? 1 : -1)))
        if j != i { density = order[j]; UISelectionFeedbackGenerator().selectionChanged() }
    }
}

/// a unit carried to another place in the rack: its chain's id as words of the Rack's own, so nothing else dropped
/// there (a text from another app) is taken for one
enum RackUnitDrag {
    static let prefix = "pung-rack-chain:"
    static func say(_ id: Int) -> String { prefix + String(id) }
    static func read(_ s: String) -> Int? { s.hasPrefix(prefix) ? Int(s.dropFirst(prefix.count)) : nil }
}

// ---- a unit --------------------------------------------------------------------------------------------------------

struct RackUnit: View {
    let store: RackStore
    let chain: RackChain
    let index: Int
    let layout: RackUnitLayout
    /// the height its plan gives it (RackOverview.plan)
    let height: CGFloat
    let narrow: Bool
    let selected: Bool
    let targeted: Bool
    var open: () -> Void
    var adding: (AddTarget) -> Void
    var settings: () -> Void
    @State private var gain = 0.0

    private var level: Double { chain.mute ? 0 : (store.levels[chain.id] ?? 0) }
    private var keys: [Int] { store.heldKeys[chain.id] ?? [] }
    private var silent: Bool { chain.mute || (store.chains.contains { $0.solo } && !chain.solo) }
    private var hue: Color { RackLook.hue(index) }

    var body: some View {
        spokenAs(framed)
    }

    /// the unit as the eye sees it: its size, its ground, the line round it, where a carried unit lands
    private var framed: some View {
        sized
            .background(RackLook.panel, in: shape)
            .overlay(shape.strokeBorder(selected || targeted ? RackLook.sound : RackLook.line, lineWidth: selected || targeted ? 2 : 1))
            .overlay(alignment: .top) { if targeted { RackLook.sound.frame(height: 3).offset(y: -5) } }   // (where it lands)
            .contentShape(shape)
            .onTapGesture { store.selection = chain.id }
            .contextMenu { menu }
            .onAppear { gain = chain.gainDb }
            .onChange(of: chain.gainDb) { _, v in if store.sliding != chain.id { gain = v } }
    }

    @ViewBuilder private var sized: some View {
        switch layout {
        case .single: compact
        case .double: double
        case .medium: medium
        case .large: large
        case .tall: tall
        }
    }

    /// the places to add on the path, as VoiceOver's actions (what the two pluses do)
    private var afterName: String { chain.instrument == nil ? "Choose a Sound" : "Add an Audio FX" }
    private func addMidi() { adding(.device(chain.id, .midi)) }
    private func addAfter() { adding(.device(chain.id, chain.instrument == nil ? RackKind.sound : RackKind.audio)) }

    /// one element for VoiceOver, with what a hand does on it as its actions (the overview's whole meaning)
    private func spokenAs<V: View>(_ v: V) -> some View {
        v.accessibilityElement(children: .ignore)
            .accessibilityLabel(spoken)
            .accessibilityValue("level \(RackText.db(chain.gainDb))")
            .accessibilityHint("Opens the chain")
            .accessibilityAddTraits(selected ? [.isButton, .isSelected] : .isButton)
            .accessibilityIdentifier("rack.unit.\(chain.id)")
            .accessibilityAction { open() }
            .accessibilityAction(named: "Open") { open() }
            .accessibilityAction(named: chain.mute ? "Unmute" : "Mute") { set("mute", !chain.mute) }
            .accessibilityAction(named: chain.solo ? "Unsolo" : "Solo") { set("solo", !chain.solo) }
            .modifier(MoreActions(unit: self))
    }

    /// the rest of the unit's actions (in two steps: one chain of them was more than the compiler would check in time)
    private struct MoreActions: ViewModifier {
        let unit: RackUnit
        func body(content: Content) -> some View {
            content
                .accessibilityAction(named: Text("Add a MIDI FX")) { unit.addMidi() }
                .accessibilityAction(named: Text(unit.afterName)) { unit.addAfter() }
                .accessibilityAction(named: Text("Move up")) { unit.move(by: -1) }
                .accessibilityAction(named: Text("Move down")) { unit.move(by: 1) }
                .accessibilityAdjustableAction { dir in
                    let step: Double = dir == .increment ? 1 : -1
                    unit.set("gain_db", Swift.max(-60.0, Swift.min(12.0, unit.chain.gainDb + step)))
                }
        }
    }

    private func set(_ key: String, _ value: Any) { Task { await store.set(chain.id, [key: value]) } }

    private func move(by d: Int) {
        let to = index + d
        guard to >= 0, to < store.chains.count else { return }
        Task { await store.move(chain: chain.id, to: to) }
    }

    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: layout == .single ? 0 : 12) }

    private var spoken: String {
        var s = "\(chain.name), \(RackText.zone(chain))"
        let path = chain.devices.map(\.name)
        s += path.isEmpty ? ", no instrument yet" : ", " + path.joined(separator: ", ")
        if chain.mute { s += ", muted" }
        if chain.solo { s += ", solo" }
        if !keys.isEmpty { s += ", \(keys.count) key\(keys.count == 1 ? "" : "s") held" }
        return s
    }

    @ViewBuilder private var menu: some View {
        Button(action: open) { Label("Open", systemImage: "arrow.right.circle") }
        Button(action: settings) { Label("Channel & keys", systemImage: "pianokeys") }
        Button { Task { await store.set(chain.id, ["mute": !chain.mute]) } } label: { Label(chain.mute ? "Unmute" : "Mute", systemImage: chain.mute ? "speaker.wave.2" : "speaker.slash") }
        Button { Task { await store.set(chain.id, ["solo": !chain.solo]) } } label: { Label(chain.solo ? "Unsolo" : "Solo", systemImage: "headphones") }
        Button { Task { await store.duplicate(chain: chain.id) } } label: { Label("Duplicate", systemImage: "plus.square.on.square") }
        Divider()
        Button(role: .destructive) { Task { await store.delete(chain: chain.id) } } label: { Label("Delete", systemImage: "trash") }
    }

    // ---- the sizes (each as high as its plan says: the units fill the window) ----

    /// two rows: which keys reach it and what leaves it on top, the sound's path below at the whole width, the
    /// instrument's own screen large
    private var tall: some View {
        HStack(spacing: 0) {
            RackRail()
            VStack(spacing: 0) {
                HStack(spacing: 0) {
                    ident(compactZone: false).frame(maxWidth: .infinity, alignment: .leading)
                    controls(full: true).frame(minWidth: 250).fixedSize(horizontal: true, vertical: false)
                }
                RackPathScroller { path(height: max(70, height - 130)).padding(.horizontal, 14) }.padding(.bottom, 6)
                    .opacity(silent ? 0.45 : 1)
            }
        }
        .frame(height: height)
    }

    private var large: some View {
        HStack(spacing: 0) {
            RackRail()
            ident(compactZone: false).frame(width: 230)
            // (never wider than its place: what the chain's controls need is theirs whatever the path holds)
            RackPathScroller { path(height: height - 36) }.opacity(silent ? 0.45 : 1)
            controls(full: true).frame(minWidth: 250).fixedSize(horizontal: true, vertical: false)
        }
        .frame(height: height)
    }

    private var medium: some View {
        HStack(spacing: 0) {
            RackRail()
            ident(compactZone: true).frame(width: narrow ? 190 : 220)
            RackPathScroller { path(height: height - 20) }.opacity(silent ? 0.45 : 1)
            controls(full: false).frame(minWidth: narrow ? 170 : 210).fixedSize(horizontal: true, vertical: false)
        }
        .frame(height: height)
    }

    /// two lines: its name and its sound's path, then its channel and keys with the keys it holds; the instrument's
    /// small screen and what leaves it beside them
    private var double: some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 5) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(String(format: "%02d", index + 1)).font(.caption.monospaced().weight(.medium)).foregroundStyle(RackLook.soft)
                    Text(chain.name).font(.headline).fixedSize(horizontal: false, vertical: true)
                    chips.opacity(silent ? 0.45 : 1)
                }
                HStack(spacing: 8) {
                    channelChip
                    Text(zoneWords).font(.caption.monospaced()).foregroundStyle(RackLook.muted).fixedSize()
                    RackZoneStrip(lo: chain.keyLo, hi: chain.keyHi, keys: keys, hue: hue).frame(width: narrow ? 110 : 180, height: 8)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if let s = chain.instrument, !narrow {
                Button(action: open) {
                    RackPicture(module: s.module).frame(width: min(300, (height - 16) * 6))
                }
                .buttonStyle(.plain).opacity(silent ? 0.45 : 1)
                .accessibilityLabel("Open \(chain.name)")
            }
            RackMeter(level: level, height: max(24, height - 30))
            Text(RackText.db(gain)).font(.caption.monospaced()).fixedSize().frame(minWidth: 48, alignment: .trailing)
            switches(height: 36)
            openButton
        }
        .padding(.leading, 14).padding(.trailing, 4)
        .frame(height: height)
    }

    private var compact: some View {
        HStack(spacing: 10) {
            Text(String(format: "%02d", index + 1)).font(.caption.monospaced().weight(.medium)).foregroundStyle(RackLook.soft)
            Circle().fill(keys.isEmpty ? RackLook.line2 : hue).frame(width: 7, height: 7)
            Text(chain.name).font(.subheadline.weight(.semibold)).fixedSize(horizontal: false, vertical: true)
                .frame(width: narrow ? 90 : 120, alignment: .leading)
            chips.frame(maxWidth: .infinity, alignment: .leading).opacity(silent ? 0.45 : 1)
            if !narrow {
                Text(RackText.zone(chain)).font(.caption.monospaced()).foregroundStyle(RackLook.muted).fixedSize()
            }
            RackHMeter(level: level).frame(width: narrow ? 50 : 90)
            switches(height: 36)
            openButton
        }
        .padding(.leading, 12).padding(.trailing, 4)
        .frame(minHeight: 44)
        .overlay(alignment: .bottom) { RackLook.line.frame(height: 1) }
    }

    private var channelChip: some View {
        Text(chain.channel < 0 ? "ANY CH" : "CH \(chain.channel + 1)").font(.caption.monospaced().weight(.medium)).fixedSize()
            .padding(.horizontal, 6).padding(.vertical, 2)
            .background(RackLook.raise2, in: RoundedRectangle(cornerRadius: 5)).foregroundStyle(RackLook.soft)
    }

    // ---- its parts ----

    /// which keys reach it: its number, name, channel, zone with the keys held, how many
    private func ident(compactZone: Bool) -> some View {
        VStack(alignment: .leading, spacing: compactZone ? 4 : 6) {
            HStack(spacing: 6) {
                Text(String(format: "%02d", index + 1)).font(.caption.monospaced().weight(.medium)).foregroundStyle(RackLook.soft)
                Text(chain.name).font(compactZone ? .headline : .title3.weight(.bold)).fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: 6) {
                channelChip
                Text(zoneWords).font(.caption.monospaced()).foregroundStyle(RackLook.muted).fixedSize()
            }
            RackZoneStrip(lo: chain.keyLo, hi: chain.keyHi, keys: keys, hue: hue).frame(height: compactZone ? 8 : 12)
            if !compactZone {
                // nothing when nothing is held ("no keys" under "all keys" read as a chain that plays none), its height kept
                Text(keys.isEmpty ? " " : "\(keys.count) key\(keys.count == 1 ? "" : "s") held")
                    .font(.caption).foregroundStyle(RackLook.live).accessibilityHidden(keys.isEmpty)
            }
        }
        .padding(.horizontal, 14).padding(.vertical, 10)
    }

    private var zoneWords: String {
        (chain.keyLo == 0 && chain.keyHi == 127) ? "all keys" : "\(RackText.note(chain.keyLo))–\(RackText.note(chain.keyHi))"
    }

    /// MIDI FX › Sound › Audio FX, in the order of the sound, the Sound with its own screen; a press goes into the
    /// chain. A quiet + stands where a MIDI FX would go (before the Sound) and where an Audio FX would go (after it).
    private func path(height: CGFloat) -> some View {
        HStack(spacing: 6) {
            let midi = chain.devices.filter { $0.kind == "midi_fx" }
            let audio = chain.devices.filter { $0.kind == "audio_fx" }
            let tile = min(height, height >= 90 ? height : 56)
            if chain.instrument != nil { addTile(.midi, height: tile) }
            ForEach(midi) { d in fxTile(d, height: height) }
            if !midi.isEmpty { arrow }
            if let s = chain.instrument {
                Button { into(s) } label: { soundTile(s, height: height) }.buttonStyle(.plain)
            } else {
                Button { adding(.device(chain.id, .sound)) } label: {
                    Label("Choose a Sound", systemImage: "plus").font(.subheadline.weight(.semibold)).fixedSize()
                        .padding(.horizontal, 24).frame(minWidth: 220, minHeight: min(height, 56))
                        .background(RoundedRectangle(cornerRadius: 10).strokeBorder(RackLook.line2, style: StrokeStyle(lineWidth: 1.5, dash: [5, 4])))
                }
                .buttonStyle(.plain)
            }
            if !audio.isEmpty { arrow }
            ForEach(audio) { d in fxTile(d, height: height) }
            if chain.instrument != nil { addTile(.audio, height: tile) }
        }
        .padding(.vertical, 8)
    }

    /// a quiet place to add a MIDI FX (before the Sound) or an Audio FX (after it), in its kind's colour
    private func addTile(_ kind: RackKind, height: CGFloat) -> some View {
        Button { adding(.device(chain.id, kind)) } label: {
            Image(systemName: "plus").font(.body.weight(.semibold))
            .foregroundStyle(RackLook.kind(kind.rawValue))
            .frame(width: 44, height: max(44, height))
            .background(RoundedRectangle(cornerRadius: 10).strokeBorder(RackLook.line2, style: StrokeStyle(lineWidth: 1, dash: [4, 4])))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(kind == .midi ? "Add a MIDI FX to \(chain.name)" : "Add an Audio FX to \(chain.name)")
    }

    private var arrow: some View {
        Image(systemName: "chevron.right").font(.caption.weight(.bold)).foregroundStyle(RackLook.muted).accessibilityHidden(true)
    }

    /// into the chain with THIS device's own panel showing (the owner, 2026-12-20: "if I click on a specific instrument
    /// in the rack view I want to see this specific instrument open in the device chain"); the chain's own way in
    /// (its name, the arrow) opens on its Sound as before
    private func into(_ d: RackDevice) {
        store.wanted = d.id
        open()
    }

    private func fxTile(_ d: RackDevice, height: CGFloat) -> some View {
        Button { into(d) } label: {
            VStack(alignment: .leading, spacing: 3) {
                if height >= 90 {
                    Text(RackLook.kindTitle(d.kind).uppercased()).font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.kind(d.kind)).fixedSize()
                }
                HStack(spacing: 5) {
                    KindDot(kind: d.kind)
                    Text(d.name).font(.subheadline.weight(.medium)).strikethrough(d.bypass).fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(.horizontal, 10).padding(.vertical, 6)
            .frame(minWidth: 96, maxWidth: narrow ? 108 : 128, minHeight: min(height, height >= 90 ? height : 52), maxHeight: min(height, height >= 90 ? height : 52), alignment: .leading)
            .background(RackLook.raise, in: RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(RackLook.line))
            .opacity(d.bypass ? 0.55 : 1)
        }
        .buttonStyle(.plain)
    }

    private func soundTile(_ d: RackDevice, height: CGFloat) -> some View {
        HStack(alignment: .center, spacing: 10) {
            if height >= 60 {
                // (the picture gives way first when the path is long, down to what still reads: build 7 in landscape beside
                // the sections, with an Audio FX, pushed level, M and S out of the window)
                RackPicture(module: d.module)
                    .frame(minWidth: 150, maxWidth: min(height >= 150 ? 620 : 320, (height - 20) * 6 * (height >= 150 ? 0.75 : height >= 120 ? 0.42 : 0.62)))
                    .layoutPriority(-1)
            }
            // (as much as its height holds: with larger type, or the keys pulled up, first the word SOUND gives way, then the
            // makers, who are named in the chain and in the list as well; the name never)
            ViewThatFits(in: .vertical) {
                words(d, height, kind: height >= 90, credit: height >= 110 && !narrow || height >= 150)
                words(d, height, kind: false, credit: height >= 110 && !narrow || height >= 150)
                words(d, height, kind: false, credit: false)
                Text(d.name).font(.subheadline.weight(.semibold)).lineLimit(1).minimumScaleFactor(0.5)
            }
            .frame(minWidth: 90, maxWidth: 190, alignment: .leading)   // (its words wrap: the picture has the room)
        }
        .padding(8)
        .frame(height: min(height, height >= 90 ? height : 52))
        .background(RackLook.raise, in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(RackLook.line))   // (quiet: orange is the chosen unit's)
        .opacity(d.bypass ? 0.55 : 1)
    }

    private func words(_ d: RackDevice, _ height: CGFloat, kind: Bool, credit: Bool) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            if kind { Text("SOUND").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.soundInk) }
            Text(d.name).font(height >= 90 ? .headline : .subheadline.weight(.semibold)).fixedSize(horizontal: false, vertical: true)
            if let s = d.sound, !s.isEmpty { Text(s).font(.caption).foregroundStyle(RackLook.soft).fixedSize(horizontal: false, vertical: true) }
            if credit { CreditWords(module: store.module(d.module)) }
        }
    }

    /// chips for the one-line unit: the path as words
    private var chips: some View {
        HStack(spacing: 6) {
            if chain.devices.isEmpty {
                Text("No instrument yet").font(.subheadline).foregroundStyle(RackLook.muted)
            }
            ForEach(Array(chain.devices.enumerated()), id: \.element.id) { i, d in
                if i > 0 { Text("›").foregroundStyle(RackLook.muted) }
                KindDot(kind: d.kind)
                Text(d.name).font(.subheadline.weight(d.kind == "instrument" ? .semibold : .regular))
                    .foregroundStyle(d.kind == "instrument" ? RackLook.fg : RackLook.soft).strikethrough(d.bypass)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    /// what leaves it: the meter, the level (a fader where there is room), mute, solo, the way in
    private func controls(full: Bool) -> some View {
        VStack(alignment: .trailing, spacing: full ? 10 : 6) {
            HStack(spacing: 8) {
                RackMeter(level: level, height: full ? 40 : 28)
                Text(RackText.db(gain)).font(.caption.monospaced()).fixedSize().frame(minWidth: 52, alignment: .trailing)
                switches(height: full ? 44 : 36)
                openButton
            }
            if full {
                DetentSlider(value: $gain, range: -60...12, detent: 0, label: "\(chain.name) level", text: RackText.db, onSlide: { store.slide(chain.id, "gain_db", $0) }) { v in
                    Task { await store.set(chain.id, ["gain_db": v]) }
                }
                .frame(minWidth: 200)
                .padding(.trailing, 6)
            }
        }
        .padding(.horizontal, 10).padding(.vertical, 8)
    }

    private func switches(height: CGFloat) -> some View {
        HStack(spacing: 6) {
            RackSwitch(title: "M", label: "Mute \(chain.name)", on: Binding(get: { chain.mute }, set: { v in Task { await store.set(chain.id, ["mute": v]) } }))
            RackSwitch(title: "S", label: "Solo \(chain.name)", on: Binding(get: { chain.solo }, set: { v in Task { await store.set(chain.id, ["solo": v]) } }),
                       fill: RackLook.live, ink: RackLook.onLive)
        }
        .frame(height: height)
    }

    private var openButton: some View {
        Button(action: open) {
            Image(systemName: "chevron.right").font(.subheadline.weight(.bold)).foregroundStyle(RackLook.soft)
                .frame(width: 36, height: 44).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Open \(chain.name)")
    }
}

/// the rack's rail at a unit's left edge: the holes a hardware rack has (quiet)
struct RackRail: View {
    var body: some View {
        VStack {
            Circle().frame(width: 5, height: 5)
            Spacer()
            Circle().frame(width: 5, height: 5)
        }
        .foregroundStyle(RackLook.ground)
        .padding(.vertical, 10)
        .frame(width: 12)
        .frame(maxHeight: .infinity)
        .background(RackLook.raise2)
        .accessibilityHidden(true)
    }
}

/// a chain's zone across the 88 keys, and the keys it holds now as dots
struct RackZoneStrip: View {
    let lo: Int
    let hi: Int
    let keys: [Int]
    let hue: Color
    var body: some View {
        GeometryReader { g in
            let x = { (m: Int) -> CGFloat in g.size.width * CGFloat(max(21, min(108, m)) - 21) / 87 }
            ZStack(alignment: .leading) {
                RoundedRectangle(cornerRadius: 4).fill(RackLook.raise2)
                RoundedRectangle(cornerRadius: 4).fill(hue.opacity(0.28))
                    .frame(width: max(4, x(hi) - x(lo))).offset(x: x(lo))
                ForEach(keys, id: \.self) { k in
                    Circle().fill(hue).frame(width: 6, height: 6).shadow(color: hue, radius: 3)
                        .offset(x: x(k) - 3)
                }
            }
        }
        .accessibilityHidden(true)
    }
}

// ---- an empty rack ---------------------------------------------------------------------------------------------------

/// a rack with nothing in it yet is the welcome (the mockups' "The first Rack is the welcome"): no screen of its own, no
/// tour, nothing to press through. What the player came for, a Sound to play, is one press away, the keyboard below
/// plays it at once, and everything else waits until it is wanted
struct RackEmpty: View {
    let store: RackStore
    let chain: RackChain?
    var adding: (AddTarget) -> Void
    @State private var inAccount = RackEmpty.registered()

    /// a first rack's Sounds: two to start from, the rest one press away (the mockup: two and the way to all of them)
    private var sounds: [RackModule] {
        let all = store.modules.filter { $0.kind == "instrument" }
        let first = ["braids", "plaits", "krautdrums", "tablor", "moog", "hush1"]
        let picked = first.compactMap { id in all.first { $0.module == id } }
        return Array((picked + all.filter { !first.contains($0.module) }).prefix(2))
    }
    private var app: Bool { store.base == "/api/rack" }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                Text(app ? "YOUR RACK · READY" : "THIS RACK · READY").font(.caption.monospaced().weight(.semibold)).tracking(1.2)
                    .foregroundStyle(RackLook.soundInk)
                Text("Pick a Sound. Play.").font(.system(.largeTitle, weight: .heavy)).accessibilityAddTraits(.isHeader)
                Text("\(store.modules.count) instruments are on this iPad. The keyboard below plays the first you choose.")
                    .font(.title3).foregroundStyle(RackLook.soft).fixedSize(horizontal: false, vertical: true)
                    .padding(.bottom, 8)
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 170), spacing: 12, alignment: .top)], spacing: 12) {
                    ForEach(sounds) { m in card(m) }
                    browse
                }
                if app && !inAccount {
                    Label("Your other Pungs: sign in with pung.live in Setup, whenever you like.", systemImage: "point.3.connected.trianglepath.dotted")
                        .font(.subheadline).foregroundStyle(RackLook.muted).padding(.top, 10)
                }
            }
            .frame(maxWidth: 900, alignment: .leading)
            .padding(28)
            .frame(maxWidth: .infinity)
        }
        .accessibilityIdentifier("rack.welcome")
    }

    private func card(_ m: RackModule) -> some View {
        Button {
            Task {
                if let c = chain { await store.add(m, to: c.id); store.arrived = c.id } else { await store.newChain(m) }
            }
        } label: {
            VStack(alignment: .leading, spacing: 8) {
                RackPicture(module: m.module)
                HStack(spacing: 6) {
                    KindDot(kind: "instrument")
                    Text("SOUND").font(.caption.monospaced().weight(.semibold)).tracking(1).foregroundStyle(RackLook.soundInk)
                }
                Text(m.name).font(.title3.weight(.bold))
                if let mk = m.maker, !mk.isEmpty { Text("Made by \(mk)").font(.caption).foregroundStyle(RackLook.muted).fixedSize(horizontal: false, vertical: true) }
            }
            .padding(12)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .background(RackLook.panel, in: RoundedRectangle(cornerRadius: 14))
            .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.line))
            .contentShape(RoundedRectangle(cornerRadius: 14))
        }
        .buttonStyle(.plain)
        .hoverEffect(.lift)
        // (one element for VoiceOver, the card as a whole: its name and its maker)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Choose \(m.name)")
        .accessibilityValue(m.maker.map { $0.isEmpty ? "" : "Made by \($0)" } ?? "")
        .accessibilityAddTraits(.isButton)
    }

    private var browse: some View {
        Button {
            if let c = chain { adding(.device(c.id, .sound)) } else { adding(.newChain) }
        } label: {
            VStack(alignment: .leading, spacing: 10) {
                Text("All \(store.modules.count) instruments").font(.title3.weight(.bold))
                Text("Sounds, Audio FX and MIDI FX, each with its maker. Search by name or by what it is.")
                    .font(.subheadline).foregroundStyle(RackLook.soft).fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 12)
                HStack(spacing: 6) {
                    Text("BROWSE").font(.caption.monospaced().weight(.semibold)).tracking(1.2)
                    Image(systemName: "arrow.right").font(.caption.weight(.bold))
                }
                .foregroundStyle(RackLook.soundInk)
            }
            .padding(16)
            .frame(maxWidth: .infinity, minHeight: 180, maxHeight: .infinity, alignment: .topLeading)
            .background(RackLook.soundBack, in: RoundedRectangle(cornerRadius: 14))
            .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.sound.opacity(0.45)))
            .contentShape(RoundedRectangle(cornerRadius: 14))
        }
        .buttonStyle(.plain)
        .hoverEffect(.lift)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("All \(store.modules.count) instruments")
        .accessibilityHint("Sounds, Audio FX and MIDI FX, each with its maker")
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("rack.welcome.browse")
    }

    /// whether this Pung is in the player's account (the app writes it where the plugin reads it too: SyncMark.swift)
    private static func registered() -> Bool {
        let url = PungEngine.group.appendingPathComponent("Pung/sync.json")
        guard let d = try? Data(contentsOf: url), let o = (try? JSONSerialization.jsonObject(with: d)) as? [String: Any] else { return false }
        return o["registered"] as? Bool ?? false
    }
}

// ---- the overview's keys ----------------------------------------------------------------------------------------------

/// the keys a hardware keyboard plays the overview with: ↑ ↓ the chains, → or ⏎ into one, M and S. A responder of its
/// own, with priority over what iPadOS does with them: as SwiftUI shortcuts the arrows and ⏎ were the scroll view's
/// (the UI test pressed → and nothing opened), and M and S are the same here for one way of doing it. It holds the keys
/// only while `active` (the overview shown, no sheet open: a sheet's search keeps its typing).
struct RackKeyCatcher: UIViewRepresentable {
    var active: Bool
    var key: (String) -> Void

    func makeUIView(context: Context) -> Catcher { Catcher() }

    func updateUIView(_ v: Catcher, context: Context) {
        v.key = key
        v.active = active
        DispatchQueue.main.async { v.claim() }
    }

    final class Catcher: UIView {
        var key: (String) -> Void = { _ in }
        var active = false
        override var canBecomeFirstResponder: Bool { active }
        override func didMoveToWindow() { super.didMoveToWindow(); DispatchQueue.main.async { self.claim() } }
        func claim() {
            if active, window != nil, !isFirstResponder { becomeFirstResponder() }
            if !active, isFirstResponder { resignFirstResponder() }
        }
        override var keyCommands: [UIKeyCommand]? {
            guard active else { return nil }
            let keys: [(String, String)] = [(UIKeyCommand.inputUpArrow, "up"), (UIKeyCommand.inputDownArrow, "down"),
                                            (UIKeyCommand.inputRightArrow, "open"), ("\r", "open"), ("m", "mute"), ("s", "solo")]
            let titles = ["up": "Previous chain", "down": "Next chain", "open": "Into the chain", "mute": "Mute", "solo": "Solo"]
            return keys.map { input, name in
                let c = UIKeyCommand(title: titles[name] ?? name, action: #selector(pressed(_:)), input: input,
                                     modifierFlags: [], propertyList: name)
                c.wantsPriorityOverSystemBehavior = true
                return c
            }
        }
        @objc func pressed(_ c: UIKeyCommand) { if let n = c.propertyList as? String { key(n) } }
    }
}
