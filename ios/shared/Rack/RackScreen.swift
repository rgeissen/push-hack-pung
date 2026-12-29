// The Pung Rack on an iPad, as the owner chose it (2026-12-20, docs/PUNG-IOS.md). It opens on the Rack: every chain at
// once (RackOverview, "Units", which replaced the Mixer); Keys shows every chain where it sits on the keyboard (RackKeys);
// Chain is the chain you play ("Split": the chains on the left, a list read by VoiceOver and driven by a keyboard; its
// signal path, its instrument's strip and its level on the right; the list folds to a narrow one). In a narrow window (a host's
// small plugin window) the list folds away and the chain is picked from the title, the iPad's own way.
import SwiftUI
import UIKit

struct RackScreen: View {
    @State var store: RackStore
    /// in the app: the sync mark opens Setup's Sharing (the plugin's mark says who keeps its library in step)
    var openSync: (() -> Void)? = nil
    @State private var mode = Mode.rack   // (the Rack opens on every chain at once: the owner, 2026-12-20)
    @State private var density = RackDensity.auto
    @State private var adding: AddTarget?
    @State private var settings: RackChain?
    @State private var naming = false
    @Environment(\.horizontalSizeClass) private var width
    @Environment(\.accessibilityReduceMotion) private var still
    /// the list of chains folded, as the player last had it: upright (folded to begin with), and on its side
    @AppStorage("pung.chains.folded.upright") private var foldedUpright = true
    @AppStorage("pung.chains.folded.wide") private var foldedWide = false
    @ScaledMetric(relativeTo: .subheadline) private var tileWidth: CGFloat = 100
    /// the keyboard to play under the Rack and Chain (RackPlayKeys): shown in the app, folded in a host's window, kept
    @AppStorage private var playKeys: Bool

    init(store: RackStore, openSync: (() -> Void)? = nil) {
        _store = State(initialValue: store)
        self.openSync = openSync
        let app = store.base == "/api/rack"
        _playKeys = AppStorage(wrappedValue: app, "pung.playkeys.shown." + (app ? "app" : "host"))
        _keysShare = AppStorage(wrappedValue: KeySpan.usual, "pung.playkeys.share." + (app ? "app" : "host"))
    }

    /// how much of the height the keys take, by their top edge; kept, for the app and a host's window apart
    @AppStorage private var keysShare: Double
    @State private var height: CGFloat = 900
    @State private var hands = KeyHands() // (what they hold sounds on from Rack to Chain, and with the keys folded)

    /// the docked keyboard's share of the height (its own, whatever the Rack holds)
    private var dock: some View {
        RackPlayKeys(store: store, share: $keysShare, room: height, hands: hands)
            .frame(height: min(max(196, height - 118), max(270, (height - 118) * keysShare)))   // (whole: the Rack's bar and its foot stay)
            .transition(.move(edge: .bottom).combined(with: .opacity))
    }

    enum Mode: String, CaseIterable { case rack = "Rack", keys = "Keys", chain = "Chain" }

    var body: some View {
        Group {
            if !store.ready {
                RackWaiting()
            } else {
                VStack(spacing: 0) {
                    RackBar(store: store, mode: $mode, density: $density, add: { adding = .newChain }, keep: startKeeping,
                            playKeys: mode == .keys ? nil : $playKeys)
                    switch mode {
                    case .rack:
                        RackOverview(store: store, density: $density, open: { id in store.selection = id; mode = .chain },
                                     adding: { adding = $0 }, settings: { settings = $0 })
                            .background(RackKeyCatcher(active: adding == nil && settings == nil && !naming) { k in   // (a sheet over the Rack has the keys)
                                switch k {
                                case "up": step(-1)
                                case "down": step(1)
                                case "open": if store.selection != nil { mode = .chain }
                                default: toggle(k)
                                }
                            })
                        if playKeys { dock }
                        foot
                    case .keys:
                        RackKeys(store: store)
                        foot
                    case .chain:
                        if width == .compact { stacked } else { beside }
                        if playKeys { dock }
                    }
                }
                .background { shortcuts }
            }
        }
        .background(RackLook.ground)
        .background(GeometryReader { g in Color.clear.onAppear { height = g.size.height }.onChange(of: g.size.height) { _, h in height = h } })
        .tint(RackLook.sound)
        .sheet(item: $adding) { t in AddSheet(store: store, target: t) }
        // a new chain made with its Sound: into it, where its panel is (the overview stays one press away)
        .onChange(of: store.arrived) { _, id in
            guard let id else { return }
            store.selection = id
            mode = .chain
            store.arrived = nil
        }
        .sheet(item: $settings) { c in ChainSettings(store: store, chain: c) }
        // saving the rack as the stack it is (a sheet of Pung's own: iOS's alert reads below Apple's own contrast and
        // text sizes, and a sheet can say before Save that a name replaces another rack, and show what is kept)
        .sheet(isPresented: $naming) { RackKeepSheet(store: store) }
        .overlay(alignment: .bottom) { RackNotice(store: store) }
        .onAppear { store.start() }
        .onDisappear { hands.hold = .off; hands.pedal = .up; hands.lift(); store.stop() }
    }

    /// in a narrow window (a host's small plugin window) the chains are a list that leads into one, the iPad's own way
    private var stacked: some View {
        NavigationSplitView {
            sidebar.toolbar(removing: .sidebarToggle).toolbar { ToolbarItem(placement: .secondaryAction) { moreMenu } }
                .navigationTitle(store.doc?.name.flatMap { $0.isEmpty ? nil : $0 } ?? "Pung Rack")
        } detail: { detail }
    }

    /// the chains beside the chain that is played. The list folds to a narrow one (the owner, 2026-12-21, from a mockup):
    /// every chain stays in it, one tap away, and the instrument's strip gets the room. The Rack's own bar above both never
    /// moves (folded away whole, in build 7, the list took it along). Upright it starts folded: beside an open list the
    /// strip is too small for a finger. What the player chooses is kept, for an upright iPad and one on its side apart.
    private var beside: some View {
        GeometryReader { g in
            let upright = g.size.width < 900
            let folded = upright ? foldedUpright : foldedWide
            HStack(spacing: 0) {
                VStack(spacing: 0) {
                    HStack(spacing: 2) {
                        if !folded {
                            Text("Chains").font(.headline).padding(.leading, 14).accessibilityAddTraits(.isHeader)
                            Spacer(minLength: 0)
                            moreMenu
                        }
                        Button {
                            withAnimation(still ? nil : .snappy(duration: 0.3)) { if upright { foldedUpright.toggle() } else { foldedWide.toggle() } }
                        } label: {
                            Image(systemName: folded ? "chevron.right.2" : "chevron.left.2").font(.body.weight(.semibold))
                                .foregroundStyle(RackLook.sound).frame(width: 44, height: 44).contentShape(Rectangle())
                        }
                        .buttonStyle(.plain).hoverEffect()
                        .accessibilityLabel(folded ? "Open the list of chains" : "Fold the list of chains")
                        .accessibilityIdentifier("rack.chains.fold")
                    }
                    .padding(.horizontal, 8).padding(.top, 8).padding(.bottom, 2)
                    if folded { narrow } else { sidebar }
                }
                .frame(width: folded ? min(150, tileWidth) : min(320, max(260, g.size.width * 0.42)))
                .background(RackLook.panel)
                RackLook.line.frame(width: 1)
                detail.frame(maxWidth: .infinity)
            }
        }
    }

    @ViewBuilder private var detail: some View {
        if let c = store.chain(store.selection) {
            ChainDetail(store: store, chain: c, adding: $adding, settings: $settings)
        } else {
            ContentUnavailableView("No chain", systemImage: "square.stack.3d.up",
                                   description: Text("Add a chain, then an instrument to play in it."))
        }
    }

    /// the list folded: each chain's name, its instrument and its level
    private var narrow: some View {
        VStack(spacing: 0) {
            ScrollView {
                VStack(spacing: 4) {
                    ForEach(store.chains) { c in
                        Button { store.selection = c.id } label: { ChainTile(store: store, chain: c, on: c.id == store.selection) }
                            .buttonStyle(.plain)
                            .contextMenu { chainMenu(c) }
                    }
                }
                .padding(.horizontal, 8).padding(.vertical, 4)
            }
            SyncMark(open: openSync, small: true).tint(RackLook.fg).padding(.vertical, 12)
        }
    }

    private var sidebar: some View {
        List(selection: Binding(get: { store.selection }, set: { store.selection = $0 })) {
            Section {
                ForEach(store.chains) { c in
                    ChainRow(store: store, chain: c)
                        .tag(c.id)
                        // (Pung's own quiet ground under the chosen one, round as everything is: a list of its own has iOS's grey)
                        .listRowBackground(RoundedRectangle(cornerRadius: 14).fill(c.id == store.selection ? RackLook.raise2 : .clear).padding(.horizontal, 8).padding(.vertical, 2))
                        .listRowSeparator(.hidden)
                        .listRowInsets(EdgeInsets(top: 6, leading: 20, bottom: 6, trailing: 18))
                        .swipeActions(edge: .trailing) {
                            Button(role: .destructive) { Task { await store.delete(chain: c.id) } } label: { Label("Delete", systemImage: "trash") }
                            Button { Task { await store.duplicate(chain: c.id) } } label: { Label("Duplicate", systemImage: "plus.square.on.square") }
                        }
                        .contextMenu { chainMenu(c) }
                }
                .onMove { from, to in
                    guard let i = from.first else { return }
                    let c = store.chains[i]
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    Task { await store.move(chain: c.id, to: to > i ? to - 1 : to) }
                }
            }
        }
        .listStyle(.plain)
        // (Pung's own ground: iOS's sidebar grey under a chosen row left its grey words under Apple's contrast)
        .scrollContentBackground(.hidden)
        .background(RackLook.panel)
        .safeAreaInset(edge: .bottom) {
            VStack(alignment: .leading, spacing: 6) {
                SyncMark(open: openSync).tint(RackLook.fg)
                RackFootLine(store: store)
            }
            .frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal, 20).padding(.vertical, 10)
            .background(RackLook.panel)
        }
        .tint(RackLook.raise2)   // (the chosen chain on a quiet ground: its words keep their own colours)
    }

    /// what the keyboard reaches, for the eye too (the iPad lists them when ⌘ is held)
    private var moreMenu: some View {
        Menu {
            Button { if let id = store.selection { adding = .device(id, .sound) } } label: { Label("Add an instrument", systemImage: "pianokeys") }
                .disabled(store.selection == nil)
            Button { if let id = store.selection { Task { await store.duplicate(chain: id) } } } label: { Label("Duplicate the chain", systemImage: "plus.square.on.square") }
                .disabled(store.selection == nil)
        } label: {   // (a finger's target, not the three dots')
            Label("More", systemImage: "ellipsis").labelStyle(.iconOnly).frame(width: 44, height: 44).contentShape(Rectangle())
        }
    }

    /// the Rack's foot in the overview and Keys: how its library stands, the tempo and the load (in Chain, the list's)
    private var foot: some View {
        HStack(spacing: 16) {
            SyncMark(open: openSync).tint(RackLook.fg)
            Spacer()
            RackFootLine(store: store)   // (it alone reads the load: the Rack's view is not made again ten times a second)
        }
        .padding(.horizontal, 20).padding(.vertical, 6)
        .background(RackLook.panel)
        .overlay(alignment: .top) { RackLook.line.frame(height: 1) }
    }

    /// the keys a hardware keyboard reaches everywhere in the Rack (the iPad lists them when ⌘ is held): ⌘0 the Rack,
    /// ⌘1 to ⌘9 a chain, ⌘⇧K Keys, ⌘D duplicate, ⌘K an instrument; in the Rack ↑ ↓ the chains, → (or ⏎) into one, M and S
    private var shortcuts: some View {
        ZStack {
            Button("The Rack") { mode = .rack }.keyboardShortcut("0", modifiers: .command)
            if adding == nil, settings == nil, !naming {
                Button("Undo") { Task { await store.step(last: true) } }.keyboardShortcut("z", modifiers: .command)
                Button("Redo") { Task { await store.step(forward: true, last: true) } }.keyboardShortcut("z", modifiers: [.command, .shift])
            }
            Button("Keys") { mode = .keys }.keyboardShortcut("k", modifiers: [.command, .shift])
            if let c = store.chain(store.selection), adding == nil, settings == nil, !naming {
                Button("Duplicate the chain") { Task { await store.duplicate(chain: c.id) } }.keyboardShortcut("d", modifiers: .command)
                Button("Add an instrument") { adding = .device(c.id, .sound) }.keyboardShortcut("k", modifiers: .command)
            }
            ForEach(Array(store.chains.prefix(9).enumerated()), id: \.element.id) { i, c in
                Button(c.name) { store.selection = c.id; mode = .chain }.keyboardShortcut(KeyEquivalent(Character("\(i + 1)")), modifiers: .command)
            }
        }
        .opacity(0).frame(width: 0, height: 0).accessibilityHidden(true).allowsHitTesting(false)
    }

    private func startKeeping() { naming = true }

    private func step(_ d: Int) {
        let ids = store.chains.map(\.id)
        guard !ids.isEmpty else { return }
        let i = store.selection.flatMap { ids.firstIndex(of: $0) } ?? (d > 0 ? -1 : ids.count)
        store.selection = ids[max(0, min(ids.count - 1, i + d))]
    }

    private func toggle(_ what: String) {
        guard let c = store.chain(store.selection) else { return }
        Task { await store.set(c.id, [what: what == "mute" ? !c.mute : !c.solo]) }
    }

    @ViewBuilder private func chainMenu(_ c: RackChain) -> some View {
        Button { settings = c } label: { Label("Channel & keys", systemImage: "pianokeys") }
        Button { Task { await store.set(c.id, ["mute": !c.mute]) } } label: { Label(c.mute ? "Unmute" : "Mute", systemImage: c.mute ? "speaker.wave.2" : "speaker.slash") }
        Button { Task { await store.set(c.id, ["solo": !c.solo]) } } label: { Label(c.solo ? "Unsolo" : "Solo", systemImage: "headphones") }
        Button { Task { await store.duplicate(chain: c.id) } } label: { Label("Duplicate", systemImage: "plus.square.on.square") }
        Divider()
        Button(role: .destructive) { Task { await store.delete(chain: c.id) } } label: { Label("Delete", systemImage: "trash") }
    }
}

/// what the sheet adds: a new chain with an instrument, or a device into a chain
enum AddTarget: Identifiable, Hashable {
    case newChain
    case device(Int, RackKind)
    var id: String { switch self { case .newChain: "new"; case let .device(c, k): "\(c)/\(k.rawValue)" } }
}

// ---- a chain in the list ---------------------------------------------------------------------------------------

struct ChainRow: View {
    let store: RackStore
    let chain: RackChain
    // (read here, not by the list: what moves makes this row again, not the Chain view and its menus)
    private var level: Double { store.levels[chain.id] ?? 0 }
    private var held: Int { store.held[chain.id] ?? 0 }

    /// MIDI FX › Sound › Audio FX, each with its kind's dot, as one text
    private var pathText: Text {
        var t = Text("")
        for (i, d) in chain.devices.enumerated() {
            if i > 0 { t = t + Text("  ›  ").foregroundColor(RackLook.muted) }
            t = t + Text("● ").foregroundColor(RackLook.kind(d.kind))
            t = t + Text(d.name).fontWeight(d.kind == "instrument" ? .semibold : .regular)
                .foregroundColor(d.bypass ? RackLook.muted : (d.kind == "instrument" ? RackLook.fg : RackLook.soft))
                .strikethrough(d.bypass)
        }
        return t
    }
    var body: some View {
        HStack(spacing: 10) {
            VStack(alignment: .leading, spacing: 5) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(chain.name).font(.headline).foregroundStyle(RackLook.fg)
                    Text(RackText.zone(chain)).font(.caption.monospaced()).foregroundStyle(RackLook.muted)
                    if chain.mute { Text("muted").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.soundInk) }
                    if chain.solo { Text("solo").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.live) }
                }
                if chain.devices.isEmpty {
                    Text("No instrument yet").font(.subheadline).foregroundStyle(RackLook.muted)
                } else {
                    pathText.font(.subheadline)   // (one text: it wraps at a large type size, never cut off)
                }
            }
            Spacer(minLength: 4)
            RackMeter(level: chain.mute ? 0 : level)
        }
        .padding(.vertical, 6)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(RackText.spoken(chain) + (held > 0 ? ", \(held) keys held" : ""))
    }
}

/// a chain in the folded list
struct ChainTile: View {
    let store: RackStore
    let chain: RackChain
    let on: Bool
    private var level: Double { store.levels[chain.id] ?? 0 }   // (read here: the list is not made again with it)
    var body: some View {
        HStack(spacing: 4) {
            VStack(alignment: .leading, spacing: 2) {
                Text(chain.name).font(.subheadline.weight(.semibold)).foregroundStyle(chain.mute ? RackLook.muted : RackLook.fg)
                    .strikethrough(chain.mute)
                Text(chain.instrument?.name ?? chain.devices.first?.name ?? "Empty").font(.caption2).foregroundStyle(chain.solo ? RackLook.live : RackLook.muted)
            }
            .fixedSize(horizontal: false, vertical: true)   // (a long name takes a second line, never cut)
            Spacer(minLength: 0)
            RackMeter(level: chain.mute ? 0 : level)
        }
        .padding(.leading, 9).padding(.trailing, 7).padding(.vertical, 9)
        .frame(maxWidth: .infinity, minHeight: 58)
        .background(on ? RackLook.raise2 : .clear, in: RoundedRectangle(cornerRadius: 14))
        .contentShape(RoundedRectangle(cornerRadius: 14))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(RackText.spoken(chain))
        .accessibilityAddTraits(on ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("rack.tile.\(chain.id)")
    }
}

// ---- the chain you play --------------------------------------------------------------------------------------

struct ChainDetail: View {
    let store: RackStore
    let chain: RackChain
    @Binding var adding: AddTarget?
    @Binding var settings: RackChain?
    @State private var shown: Int?          // the device whose strip shows (its id); the instrument first
    @State private var sounds = false
    @State private var undo: StripUndo?     // the last choice of strips, while it can be taken back

    private var device: RackDevice? { chain.device(shown) }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                header
                path
                if let d = device { StripCard(store: store, device: d, module: store.module(d.module), sounds: $sounds, undo: $undo) } else { empty }
                level
            }
            .padding(18)
        }
        .background(RackLook.ground)
        .overlay(alignment: .bottom) { UndoToast(undo: $undo) }
        .overlay(alignment: .bottom) { SavedToast(store: store) }
        .onChange(of: device?.n) { _, _ in undo = nil }
        .navigationTitle(chain.name)
        .navigationBarTitleDisplayMode(.inline)
        // (a device pressed in the overview is the one shown: RackStore.wanted)
        .onChange(of: chain.id) { _, _ in shown = store.takeWanted(); sounds = false }
        .onAppear { if let w = store.takeWanted() { shown = w; sounds = false } }
        .onChange(of: store.wanted) { _, w in if w != nil, chain.devices.contains(where: { $0.id == w }) { shown = store.takeWanted(); sounds = false } }
    }

    private var header: some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(chain.name).font(.largeTitle.weight(.heavy))
                Text(RackText.zone(chain) + (chain.velLo > 1 || chain.velHi < 127 ? " · velocity \(chain.velLo)–\(chain.velHi)" : " · every velocity")
                     + (chain.transpose != 0 ? " · \(chain.transpose > 0 ? "+" : "")\(chain.transpose) st" : ""))
                    .font(.subheadline.monospaced()).foregroundStyle(RackLook.muted)
            }
            Spacer()
            Button { settings = chain } label: { Label("Channel & keys", systemImage: "pianokeys") }
                .buttonStyle(.bordered).controlSize(.large)
        }
    }

    // MIDI FX › Sound › Audio FX, each a card; the one whose panel shows is marked
    private var path: some View {
        RackFlow(spacing: 10, lineSpacing: 10) {   // (every card in view: a long chain wraps to a second row)
                addButton(.midi, "Add a MIDI FX")
                ForEach(chain.devices) { d in
                    DeviceCard(device: d, shown: d.id == device?.id)
                        .onTapGesture { shown = d.id; sounds = false }
                        .contextMenu { deviceMenu(d) }
                    if d.id != chain.devices.last?.id { Image(systemName: "arrow.right").foregroundStyle(RackLook.muted).accessibilityHidden(true) }
                }
                if chain.instrument == nil { addButton(.sound, "Choose a Sound") }
                addButton(.audio, "Add an Audio FX")
        }
    }

    private func addButton(_ k: RackKind, _ label: String) -> some View {
        Button { adding = .device(chain.id, k) } label: {
            VStack(spacing: 4) {
                Image(systemName: "plus").font(.title3)
                Text(k.title).font(.caption.monospaced().weight(.semibold))
            }
            .frame(minWidth: k == .sound ? 120 : 80, minHeight: 76)
            .foregroundStyle(RackLook.kind(k.rawValue))
            .background(RoundedRectangle(cornerRadius: 12).strokeBorder(RackLook.line2, style: StrokeStyle(lineWidth: 1.5, dash: [5, 4])))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
    }

    @ViewBuilder private func deviceMenu(_ d: RackDevice) -> some View {
        Button { shown = d.id; sounds = true } label: { Label("Sounds", systemImage: "music.note.list") }
        Button { Task { await store.bypass(d, !d.bypass) } } label: { Label(d.bypass ? "Switch on" : "Bypass", systemImage: "power") }
        if let i = chain.devices.firstIndex(of: d) {
            if i > 0 { Button { Task { await store.move(d, to: i - 1) } } label: { Label("Move left", systemImage: "arrow.left") } }
            if i < chain.devices.count - 1 { Button { Task { await store.move(d, to: i + 1) } } label: { Label("Move right", systemImage: "arrow.right") } }
        }
        Divider()
        Button(role: .destructive) { Task { await store.remove(d) } } label: { Label("Remove", systemImage: "trash") }
    }

    private var empty: some View {
        Button { adding = .device(chain.id, .sound) } label: {
            VStack(spacing: 10) {
                Image(systemName: "pianokeys").font(.largeTitle)
                Text("Choose an instrument for \(chain.name)").font(.headline)
                Text("Its controls show here.").font(.subheadline).foregroundStyle(RackLook.muted)
            }
            .frame(maxWidth: .infinity, minHeight: 180)
            .background(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.line2, style: StrokeStyle(lineWidth: 1.5, dash: [6, 5])))
        }
        .buttonStyle(.plain)
    }

    private var level: some View {
        ChainStrip(store: store, chain: chain, named: false)
            .padding(.horizontal, 16).padding(.vertical, 12)
            .background(RackLook.panel, in: RoundedRectangle(cornerRadius: 14))
            .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.line))
    }
}

/// an instrument's strip in its chain (site/docs/PANEL-STRIP.md): its name, the sound it has (a press: its sounds),
/// Panel | Sounds, and its strips one under the other, with the bar that says which are shown
struct StripCard: View {
    let store: RackStore
    let device: RackDevice
    let module: RackModule?
    @Binding var sounds: Bool
    @Binding var undo: StripUndo?
    @Environment(\.dynamicTypeSize) private var typeSize
    @State private var width: CGFloat = 1000

    /// the instrument's name and its sound's: as many lines as they need, at every text size. A long name goes on in a second
    /// line where the first is full; it is never cut (Apple's audit: "Text clipped", 2026-12-23, of a name held to one)
    @ViewBuilder private var names: some View {
        Text(device.name).font(.title2.weight(.heavy)).fixedSize(horizontal: false, vertical: true).layoutPriority(2)
        if let s = device.sound, !s.isEmpty {
            Button { sounds.toggle() } label: {
                HStack(spacing: 7) {
                    Circle().fill(RackLook.live).frame(width: 7, height: 7)
                    Text(s).font(.subheadline.weight(.semibold)).multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                    Image(systemName: "chevron.right").font(.caption.weight(.bold)).foregroundStyle(RackLook.muted)
                }
                .foregroundStyle(RackLook.fg)
                .padding(.horizontal, 13).padding(.vertical, 6).frame(minHeight: 36)
                .background(RackLook.raise, in: RoundedRectangle(cornerRadius: 18))
            }
            .buttonStyle(.plain)
            .accessibilityLabel("\(s), the sound it has").accessibilityHint("Shows its sounds")
            .layoutPriority(1)   // (before the empty space beside it)
        }
    }

    /// lines: how many "Save sound" may take (nil: as many as it needs)
    @ViewBuilder private func hands(_ lines: Int?) -> some View {
        // Save, in one press, whatever stands there now: the panel, or a sound tried in the list (which is then
        // the sound it has: Pung closes the list itself)
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            Task { if await store.saveSound(device.n) { sounds = false } }
        } label: {
            Text("Save sound").font(.subheadline.weight(.semibold)).lineLimit(lines).fixedSize(horizontal: lines != nil, vertical: true)
                .foregroundStyle(RackLook.fg)
                .padding(.horizontal, 14).frame(minHeight: 36)
                .background(RackLook.raise2, in: Capsule())
                .contentShape(Rectangle().inset(by: -4))
        }
        .buttonStyle(.plain).disabled(device.n < 0)
        .accessibilityIdentifier("sound.save")
        Picker("Show", selection: $sounds) {
            Text("Panel").tag(false)
            Text("Sounds").tag(true)
        }
        .pickerStyle(.segmented).frame(width: 200)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            // (in one line; at a larger text size, or in a plug-in's small window, wrapped as words are. The same views either
            // way: AnyLayout, not two of each)
            let wraps = typeSize > .xLarge || width < 560, lines: Int? = wraps ? nil : 1
            (wraps ? AnyLayout(RackFlow(spacing: 12, lineSpacing: 8)) : AnyLayout(HStackLayout(spacing: 12))) {
                names
                if !wraps { Spacer(minLength: 8) }
                hands(lines)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
            CreditLine(module: module).padding(.top, -8)
            if device.n >= 0 {
                PanelView(device: device.n, sounds: sounds, name: device.name) { undo = $0 }
                    .id(device.n)
            } else {
                RoundedRectangle(cornerRadius: 12).fill(RackLook.raise).aspectRatio(6, contentMode: .fit)
                    .overlay { Label { Text("Waking \(device.name)…") } icon: { PungWait(size: 18) }.foregroundStyle(RackLook.muted) }
            }
        }
        .padding(12)
        .background(RackLook.panel, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.line))
    }
}

struct DeviceCard: View {
    let device: RackDevice
    let shown: Bool
    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(RackLook.kindTitle(device.kind).uppercased()).font(.caption.monospaced().weight(.semibold))
                .foregroundStyle(RackLook.kind(device.kind))
            Text(device.name).font(.headline).strikethrough(device.bypass).fixedSize(horizontal: false, vertical: true)
            // (who made it stands under its name with its panel, below: StripCard)
        }
        .padding(.horizontal, 12).padding(.vertical, 10)
        .frame(minWidth: 130, maxWidth: 200, alignment: .leading)
        .frame(minHeight: 76)
        .background(shown && device.kind == "instrument" ? RackLook.soundBack : RackLook.raise, in: RoundedRectangle(cornerRadius: 12))
        .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(shown ? RackLook.kind(device.kind) : RackLook.line, lineWidth: shown ? 2 : 1))
        .opacity(device.bypass ? 0.55 : 1)
        .contentShape(RoundedRectangle(cornerRadius: 12))
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(shown ? [.isButton, .isSelected] : .isButton)   // (the one whose panel shows, said)
        .accessibilityHint("Shows its panel. Touch and hold for more.")
        .accessibilityIdentifier("rack.device.\(device.module)")
    }
}

// ---- a chain's strip (its level in the chain view) ----------------------------------------------------------------

/// a chain's strip: its level (the strip's own control, never squeezed), pan, meter, mute and solo. One row where it
/// fits, two lines where it does not (a narrow window, a portrait iPad, a large type size).
struct ChainStrip: View {
    let store: RackStore
    let chain: RackChain
    let named: Bool
    private var level: Double { store.levels[chain.id] ?? 0 }   // (read here: the chain's view is not made again with it)
    @State private var gain = 0.0
    @State private var pan = 0.0

    @State private var width: CGFloat = 0
    @Environment(\.dynamicTypeSize) private var typeSize

    /// one row only where it has its room at a usual type size: a row that only "fits" by squeezing its words is not one
    private var wide: Bool { width >= (named ? 860 : 720) && typeSize <= .large }

    var body: some View {
        Group {
            if wide {
                HStack(spacing: 14) {
                    name
                    levelControl.frame(minWidth: 200)
                    panControl
                    RackMeter(level: chain.mute ? 0 : level, height: 34)
                    switches
                }
            } else {
                VStack(alignment: .leading, spacing: 10) {
                    HStack(spacing: 12) {
                        name
                        Spacer(minLength: 8)
                        RackMeter(level: chain.mute ? 0 : level, height: 28)
                        switches
                    }
                    levelControl
                    panControl
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(GeometryReader { g in
            Color.clear.onAppear { width = g.size.width }.onChange(of: g.size.width) { _, w in width = w }
        })
        .onAppear { gain = chain.gainDb; pan = chain.pan }
        .onChange(of: chain) { _, c in if store.sliding != c.id { gain = c.gainDb; pan = c.pan } }
    }

    @ViewBuilder private var name: some View {
        if named {
            VStack(alignment: .leading, spacing: 5) {
                Text(chain.name).font(.headline).fixedSize()
                HStack(spacing: 4) { ForEach(chain.devices) { KindDot(kind: $0.kind) } }
            }
        } else {
            Text("Level").font(.subheadline).foregroundStyle(RackLook.muted).fixedSize()
        }
    }

    private var levelControl: some View {
        HStack(spacing: 10) {
            DetentSlider(value: $gain, range: -60...12, detent: 0, label: "\(chain.name) level", text: RackText.db, onSlide: { store.slide(chain.id, "gain_db", $0) }) { v in
                Task { await store.set(chain.id, ["gain_db": v]) }
            }
            .layoutPriority(1)
            Text(RackText.db(gain)).font(.caption.monospaced()).fixedSize().frame(minWidth: 56, alignment: .leading)
        }
    }

    private var panControl: some View {
        HStack(spacing: 10) {
            Text("Pan").font(.subheadline).foregroundStyle(RackLook.muted).fixedSize()
            DetentSlider(value: $pan, range: -1...1, detent: 0, label: "\(chain.name) pan", text: RackText.pan, onSlide: { store.slide(chain.id, "pan", $0) }) { v in
                Task { await store.set(chain.id, ["pan": v]) }
            }
            .frame(minWidth: 120, maxWidth: wide ? 120 : .infinity)
            Text(RackText.pan(pan)).font(.caption.monospaced()).fixedSize().frame(minWidth: 30, alignment: .leading)
        }
    }

    private var switches: some View {
        HStack(spacing: 8) {
            RackSwitch(title: "M", label: "Mute \(chain.name)", on: Binding(get: { chain.mute }, set: { v in Task { await store.set(chain.id, ["mute": v]) } }))
            RackSwitch(title: "S", label: "Solo \(chain.name)", on: Binding(get: { chain.solo }, set: { v in Task { await store.set(chain.id, ["solo": v]) } }))
        }
    }
}

struct MasterRow: View {
    let store: RackStore
    let master: RackChain
    let level: Double
    @State private var gain = 0.0
    var body: some View {
        HStack(spacing: 14) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Master").font(.headline)
                Text(master.limiter == true ? "limiter on" : "limiter off").font(.caption.monospaced()).foregroundStyle(RackLook.muted)
            }
            .frame(minWidth: 140, alignment: .leading)
            DetentSlider(value: $gain, range: -60...12, detent: 0, label: "Master level", text: RackText.db, onSlide: { store.slide(0, "gain_db", $0) }) { v in
                Task { await store.setMaster(["gain_db": v]) }
            }
            .frame(minWidth: 180).layoutPriority(1)
            Text(RackText.db(gain)).font(.caption.monospaced()).frame(minWidth: 60, alignment: .leading)
            RackMeter(level: level, height: 34)
            RackSwitch(title: "Limiter", label: "Limiter on the master", on: Binding(get: { master.limiter == true }, set: { v in Task { await store.setMaster(["limiter": v]) } }))
        }
        .padding(.vertical, 8)
        .onAppear { gain = master.gainDb }
        .onChange(of: master) { _, m in if store.sliding != 0 { gain = m.gainDb } }
    }
}

// ---- adding --------------------------------------------------------------------------------------------------------

struct AddSheet: View {
    let store: RackStore
    let target: AddTarget
    @Environment(\.dismiss) private var dismiss
    @State private var kind = RackKind.sound
    @State private var search = ""

    private var title: String {
        switch target {
        case .newChain: return "New chain"
        case let .device(c, _): return "Add to \(store.chain(c)?.name ?? "the chain")"
        }
    }

    private var list: [RackModule] {
        store.modules.filter { $0.kind == kind.rawValue }
            .filter { search.isEmpty || $0.name.localizedCaseInsensitiveContains(search)
                || ($0.madeByText ?? "").localizedCaseInsensitiveContains(search) || ($0.tags ?? "").localizedCaseInsensitiveContains(search) }
    }

    var body: some View {
        NavigationStack {
            List(list) { m in
                // (the row chooses it; the line under it says who made it, and a press there everybody)
                VStack(alignment: .leading, spacing: 0) {
                    Button { pick(m) } label: {
                        VStack(alignment: .leading, spacing: 6) {
                            RackPicture(module: m.module).frame(maxWidth: 360, alignment: .leading)
                            Text(m.name).font(.headline).foregroundStyle(RackLook.fg)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(m.name)
                    .accessibilityIdentifier("rack.add.\(m.module)")
                    CreditLine(module: m)
                }
                .padding(.vertical, 4)
            }
            .overlay { if list.isEmpty { ContentUnavailableView.search(text: search) } }
            .searchable(text: $search, prompt: "Search")
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .tint(RackLook.sound)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { SheetCancel { dismiss() } }
                ToolbarItem(placement: .principal) {
                    Picker("Kind", selection: $kind) { ForEach(kinds) { Text($0.title).tag($0) } }
                        .pickerStyle(.segmented).frame(width: 300)
                }
            }
        }
        .onAppear { if case let .device(_, k) = target { kind = k } }
    }

    private var kinds: [RackKind] {
        if case .newChain = target { return [.sound, .audio, .midi] }   // (a chain may begin with an effect: audio in)
        return RackKind.allCases
    }

    private func pick(_ m: RackModule) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        dismiss()
        Task {
            switch target {
            case .newChain: await store.newChain(m)
            case let .device(c, _): await store.add(m, to: c)
            }
        }
    }
}

// ---- a chain's channel and keys ----------------------------------------------------------------------------------

struct ChainSettings: View {
    let store: RackStore
    let chain: RackChain
    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @State private var channel = -1
    @State private var lo = 0
    @State private var hi = 127
    @State private var vlo = 1
    @State private var vhi = 127
    @State private var transpose = 0

    var body: some View {
        NavigationStack {
            Form {
                Section("Name") { TextField("Name", text: $name) }
                Section {
                    Picker("MIDI channel", selection: $channel) {
                        Text("Any").tag(-1)
                        ForEach(0..<16, id: \.self) { Text("\($0 + 1)").tag($0) }
                    }
                } footer: { Text("The chain plays what arrives on this channel. Each chain on its own channel: one keyboard part each.") }
                Section("Keys") {
                    Stepper("Lowest: \(RackText.note(lo))", value: $lo, in: 0...hi)
                    Stepper("Highest: \(RackText.note(hi))", value: $hi, in: lo...127)
                    Stepper("Transpose: \(transpose > 0 ? "+" : "")\(transpose) semitones", value: $transpose, in: -48...48)
                }
                Section("Velocity") {
                    Stepper("Softest: \(vlo)", value: $vlo, in: 1...vhi)
                    Stepper("Hardest: \(vhi)", value: $vhi, in: vlo...127)
                }
            }
            .navigationTitle(chain.name)
            .navigationBarTitleDisplayMode(.inline)
            .tint(RackLook.sound)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { SheetCancel { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") {
                        let f: [String: Any] = ["name": name, "channel": channel, "key_lo": lo, "key_hi": hi,
                                                "vel_lo": vlo, "vel_hi": vhi, "transpose": transpose]
                        dismiss()
                        Task { await store.set(chain.id, f) }
                    }
                }
            }
        }
        .onAppear {
            name = chain.name; channel = chain.channel; lo = chain.keyLo; hi = chain.keyHi
            vlo = chain.velLo; vhi = chain.velHi; transpose = chain.transpose
        }
    }
}

/// the rack saved as the stack it is, under a name (build 10; the owner, 2026-12-20: "can you save a rack configuration
/// as a stack?"): the rack's own name offered (saving under it again keeps it up to date), what is kept already listed
/// (a press takes its name), and said before Save when a name would replace another rack
struct RackKeepSheet: View {
    let store: RackStore
    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @State private var kept: [String] = []
    @FocusState private var typing: Bool
    /// Save was pressed with no name: said under the field
    @State private var empty = false

    private var own: String { RackStore.fileName(store.doc?.name ?? "") }
    private var file: String { RackStore.fileName(name) }
    /// another kept rack of this name (the rack's own is not "another")
    private var replaces: Bool { !file.isEmpty && file != own && kept.contains(file) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Name", text: $name)
                        .focused($typing)
                        .submitLabel(.done)
                        .onSubmit(save)
                        .onChange(of: name) { _, _ in empty = false }
                        .accessibilityIdentifier("rack.keep.name")
                        .listRowBackground(RackLook.panel)
                } footer: {
                    if replaces {
                        Label("A rack named “\(file)” is kept already. Saving replaces it, here and on your other Pungs.",
                              systemImage: "exclamationmark.triangle")
                            .foregroundStyle(RackLook.warn)
                            .accessibilityIdentifier("rack.keep.replaces")
                    } else if empty {
                        Text("Give the rack a name.").foregroundStyle(RackLook.fg)
                    } else {
                        Text("Every chain, every sound and the mixer, kept as a stack. It opens again exactly as it stands: here, in a host, and on your other Pungs.")
                            .foregroundStyle(RackLook.fg)
                    }
                }
                // (the Save in the sheet, not in its bar: a bar's button keeps one size whatever the player's text size)
                Section {
                    Button(action: save) {
                        Text(replaces ? "Replace" : "Save").font(.headline).frame(maxWidth: .infinity, minHeight: 44)
                    }
                    .buttonStyle(.borderedProminent).tint(replaces ? RackLook.warn : RackLook.sound).foregroundStyle(RackLook.onSound)
                    .listRowBackground(Color.clear).listRowInsets(EdgeInsets())
                    .accessibilityIdentifier("rack.keep.save")
                }
                if !kept.isEmpty {
                    Section {
                        ForEach(kept, id: \.self) { k in
                            Button { name = k } label: {
                                HStack {
                                    Text(k).foregroundStyle(RackLook.fg)
                                    Spacer()
                                    if k == own { Text("this rack").font(.footnote).foregroundStyle(RackLook.fg) }
                                }
                            }
                            .accessibilityHint("Takes its name")
                            .listRowBackground(RackLook.panel)
                        }
                    } header: {
                        Text("Kept on this iPad").foregroundStyle(RackLook.fg)
                    }
                }
            }
            // (Pung's own ground and panels: the words are in Pung's ink, which the system's grouped grey does not carry)
            .scrollContentBackground(.hidden)
            .background(RackLook.ground)
            .navigationTitle("Save the rack")
            .navigationBarTitleDisplayMode(.inline)
            .tint(RackLook.sound)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { SheetCancel { dismiss() } }
            }
        }
        .presentationDetents([.medium, .large])
        .task {
            kept = await store.keptNames().sorted { $0.localizedStandardCompare($1) == .orderedAscending }
            let n = store.doc?.name ?? ""
            name = !n.isEmpty && n != "Pung Rack" ? n : suggested()
            typing = true
        }
    }

    /// a name to start from when the rack has none of its own: its first Sound's ("Braids rack"), never one kept already
    private func suggested() -> String {
        let base = store.chains.lazy.compactMap { $0.instrument?.name }.first.map { "\($0) rack" } ?? "My rack"
        var n = base, i = 2
        while kept.contains(RackStore.fileName(n)) { n = "\(base) \(i)"; i += 1 }
        return n
    }

    private func save() {
        guard !file.isEmpty else { empty = true; typing = true; return }
        let n = name.trimmingCharacters(in: .whitespacesAndNewlines)
        dismiss()
        Task { await store.keep(as: n) }
    }
}

/// another name for a sound that is saved already: nothing is lost by leaving
struct NameSheet: View {
    let was: String
    let named: (String) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @FocusState private var typing: Bool

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Name", text: $name).focused($typing).submitLabel(.done).onSubmit(done)
                        .accessibilityIdentifier("sound.name")
                        .listRowBackground(RackLook.panel)
                }
                Section {
                    Button(action: done) { Text("Rename").font(.headline).frame(maxWidth: .infinity, minHeight: 44) }
                        .buttonStyle(.borderedProminent).tint(RackLook.sound).foregroundStyle(RackLook.onSound)
                        .listRowBackground(Color.clear).listRowInsets(EdgeInsets())
                        .accessibilityIdentifier("sound.name.done")
                }
            }
            .scrollContentBackground(.hidden).background(RackLook.ground)
            .navigationTitle("Name the sound").navigationBarTitleDisplayMode(.inline)
            .tint(RackLook.sound)
            .toolbar { ToolbarItem(placement: .cancellationAction) { SheetCancel { dismiss() } } }
        }
        .presentationDetents([.medium, .large])
        .onAppear { name = was; typing = true }
    }

    private func done() {
        let to = name.trimmingCharacters(in: .whitespacesAndNewlines)
        dismiss()
        if !to.isEmpty, to != was { named(to) }
    }
}

// ---- waiting and what was refused ------------------------------------------------------------------------------

/// Pung starts a moment after the plugin or the app (it lays its instruments out): said, never a blank window
struct RackWaiting: View {
    var body: some View {
        VStack(spacing: 14) {
            PungMark(size: 56, working: true)
            Text("Pung is waking its instruments").font(.headline)
            Text("The Rack opens as soon as they are ready. The first time takes a little longer.")
                .font(.subheadline).foregroundStyle(RackLook.muted).multilineTextAlignment(.center)
        }
        .padding(40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(RackLook.ground)
    }
}

/// a long change while it runs, and a refusal after it, at the foot of the window
struct RackNotice: View {
    let store: RackStore
    var body: some View {
        Group {
            if let d = store.doing {
                Label { Text(d + "…") } icon: { PungWait(size: 18) }
            } else if let p = store.problem {
                Label(p, systemImage: "exclamationmark.triangle").foregroundStyle(RackLook.warn)
                    .onTapGesture { store.problem = nil }
            } else if let t = store.told {
                Label(t, systemImage: "checkmark.circle").foregroundStyle(RackLook.fg)
                    .accessibilityIdentifier("rack.told")
            }
        }
        .font(.subheadline)
        .padding(.horizontal, 16).padding(.vertical, 10)
        .background(.regularMaterial, in: Capsule())
        .padding(.bottom, 16)
        .opacity(store.doing == nil && store.problem == nil && store.told == nil ? 0 : 1)
        .animation(.easeInOut(duration: 0.2), value: store.doing)
        .animation(.easeInOut(duration: 0.2), value: store.problem)
        .animation(.easeInOut(duration: 0.2), value: store.told)
        .onChange(of: store.told) { _, t in
            if let t { UIAccessibility.post(notification: .announcement, argument: t) }
        }
    }
}

/// a switch on a strip (mute, solo, the limiter): a touch area of 44 points at least, its state in its colour and
/// said to VoiceOver
struct RackSwitch: View {
    let title: String
    let label: String
    @Binding var on: Bool
    /// its colour when on: the Sound's orange (Mute, the limiter), cyan for Solo (as the overview has it)
    var fill: Color = RackLook.sound
    var ink: Color = RackLook.onSound
    var body: some View {
        Button { on.toggle(); UISelectionFeedbackGenerator().selectionChanged() } label: {
            Text(title).font(.subheadline.weight(.semibold)).fixedSize()
                .frame(minWidth: 44, minHeight: 44)
                .padding(.horizontal, title.count > 1 ? 8 : 0)
                .foregroundStyle(on ? ink : RackLook.soft)
                .background(on ? fill : RackLook.raise, in: RoundedRectangle(cornerRadius: 9))
                .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(on ? fill : RackLook.line2))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
        .accessibilityValue(on ? "on" : "off")
        .accessibilityAddTraits(on ? [.isButton, .isSelected] : .isButton)
    }
}

/// cards in rows that wrap, as words do: a chain's whole signal path in view at any width and any type size
struct RackFlow: Layout {
    var spacing: CGFloat = 10
    var lineSpacing: CGFloat = 10

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let rows = arrange(proposal.width ?? .infinity, subviews)
        let w = rows.map { $0.width }.max() ?? 0
        let h = rows.reduce(0) { $0 + $1.height } + lineSpacing * CGFloat(max(0, rows.count - 1))
        return CGSize(width: proposal.width ?? w, height: h)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var y = bounds.minY
        for row in arrange(bounds.width, subviews) {
            var x = bounds.minX
            for i in row.items {
                let s = subviews[i].sizeThatFits(.unspecified)
                subviews[i].place(at: CGPoint(x: x, y: y + (row.height - s.height) / 2), proposal: ProposedViewSize(s))
                x += s.width + spacing
            }
            y += row.height + lineSpacing
        }
    }

    private struct Row { var items: [Int] = []; var width: CGFloat = 0; var height: CGFloat = 0 }

    private func arrange(_ width: CGFloat, _ subviews: Subviews) -> [Row] {
        var rows = [Row()]
        for i in subviews.indices {
            let s = subviews[i].sizeThatFits(.unspecified)
            let add = rows[rows.count - 1].items.isEmpty ? s.width : rows[rows.count - 1].width + spacing + s.width
            if add > width && !rows[rows.count - 1].items.isEmpty {
                rows.append(Row())
            }
            var r = rows[rows.count - 1]
            r.width = r.items.isEmpty ? s.width : r.width + spacing + s.width
            r.height = max(r.height, s.height)
            r.items.append(i)
            rows[rows.count - 1] = r
        }
        return rows
    }
}

/// a sheet's Cancel as the system draws it: from iPadOS 26 its own close mark (on glass), before that the word
struct SheetCancel: View {
    let action: () -> Void
    var body: some View {
        Group {
            if #available(iOS 26.0, *) {
                Button(role: .cancel, action: action)
            } else {
                Button("Cancel", role: .cancel, action: action)
            }
        }
        .accessibilityIdentifier("sheet.cancel")
    }
}

/// the tempo and the load at the Rack's foot: a view of its own, the only one that reads the load (RackScreen)
struct RackFootLine: View {
    let store: RackStore
    var body: some View {
        var s = [String]()
        if let t = store.doc?.tempo { s.append(String(format: "%.0f BPM", t)) }
        s.append("load \(Int((store.load * 100).rounded()))%")
        return Text(s.joined(separator: " · ")).font(.footnote.monospaced()).foregroundStyle(RackLook.fg)
    }
}
