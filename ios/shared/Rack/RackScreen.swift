// The Pung Rack on an iPad, as the owner chose it (2026-12-20, "Split", docs/PUNG-IOS.md): the chains on the left, a
// list read by VoiceOver and driven by a keyboard; the chain you play on the right, its signal path, its instrument's own
// panel at the whole width, its level; the Mixer one tap away. In a narrow window (a host's small plugin window) the
// list folds away and the chain is picked from the title, the iPad's own way.
import SwiftUI
import UIKit

struct RackScreen: View {
    @State var store: RackStore
    @State private var mode = Mode.chains
    @State private var adding: AddTarget?
    @State private var settings: RackChain?
    @State private var column = NavigationSplitViewVisibility.all

    enum Mode: String, CaseIterable { case chains = "Chains", mixer = "Mixer" }

    var body: some View {
        Group {
            if !store.ready {
                RackWaiting()
            } else {
                NavigationSplitView(columnVisibility: $column) {
                    sidebar
                        .navigationSplitViewColumnWidth(min: 300, ideal: 360, max: 420)
                } detail: {
                    switch mode {
                    case .chains:
                        if let c = store.chain(store.selection) {
                            ChainDetail(store: store, chain: c, adding: $adding, settings: $settings)
                        } else {
                            ContentUnavailableView("No chain", systemImage: "square.stack.3d.up",
                                                   description: Text("Add a chain, then an instrument to play in it."))
                        }
                    case .mixer:
                        MixerView(store: store)
                    }
                }
                .navigationSplitViewStyle(.balanced)
            }
        }
        .background(RackLook.ground)
        .tint(RackLook.sound)
        .sheet(item: $adding) { t in AddSheet(store: store, target: t) }
        .sheet(item: $settings) { c in ChainSettings(store: store, chain: c) }
        .overlay(alignment: .bottom) { RackNotice(store: store) }
        .onAppear { store.start() }
        .onDisappear { store.stop() }
    }

    private var sidebar: some View {
        List(selection: Binding(get: { store.selection }, set: { store.selection = $0; if $0 != nil { mode = .chains } })) {
            Section {
                ForEach(store.chains) { c in
                    ChainRow(chain: c, level: store.levels[c.id] ?? 0, held: store.held[c.id] ?? 0)
                        .tag(c.id)
                        .swipeActions(edge: .trailing) {
                            Button(role: .destructive) { Task { await store.delete(chain: c.id) } } label: { Label("Delete", systemImage: "trash") }
                        }
                        .contextMenu { chainMenu(c) }
                }
                .onMove { from, to in
                    guard let i = from.first else { return }
                    let c = store.chains[i]
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    Task { await store.move(chain: c.id, to: to > i ? to - 1 : to) }
                }
            } footer: {
                Text(footer).font(.caption.monospaced()).foregroundStyle(RackLook.muted)
            }
        }
        .listStyle(.sidebar)
        .tint(RackLook.raise2)   // (the chosen chain on a quiet ground: its words keep their own colours)
        .navigationTitle(store.doc?.name.flatMap { $0.isEmpty ? nil : $0 } ?? "Pung Rack")
        .toolbar {
            ToolbarItem(placement: .principal) {
                Picker("View", selection: $mode) { ForEach(Mode.allCases, id: \.self) { Text($0.rawValue) } }
                    .pickerStyle(.segmented).frame(width: 180)
            }
            ToolbarItem(placement: .primaryAction) {
                Button { adding = .newChain } label: { Label("New chain", systemImage: "plus") }
                    .keyboardShortcut("n", modifiers: .command)
            }
        }
        .background {   // (keyboard: ⌘1 chains, ⌘2 mixer, ⌘K an instrument for the chain shown)
            Group {
                Button("") { mode = .chains }.keyboardShortcut("1", modifiers: .command)
                Button("") { mode = .mixer }.keyboardShortcut("2", modifiers: .command)
                Button("") { if let id = store.selection { adding = .device(id, .sound) } }.keyboardShortcut("k", modifiers: .command)
            }
            .opacity(0).accessibilityHidden(true)
        }
    }

    private var footer: String {
        var s = [String]()
        if let t = store.doc?.tempo { s.append(String(format: "%.0f BPM", t)) }
        s.append("load \(Int((store.load * 100).rounded()))%")
        return s.joined(separator: " · ")
    }

    @ViewBuilder private func chainMenu(_ c: RackChain) -> some View {
        Button { settings = c } label: { Label("Channel & keys", systemImage: "pianokeys") }
        Button { Task { await store.set(c.id, ["mute": !c.mute]) } } label: { Label(c.mute ? "Unmute" : "Mute", systemImage: c.mute ? "speaker.wave.2" : "speaker.slash") }
        Button { Task { await store.set(c.id, ["solo": !c.solo]) } } label: { Label(c.solo ? "Unsolo" : "Solo", systemImage: "headphones") }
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
    let chain: RackChain
    let level: Double
    let held: Int
    var body: some View {
        HStack(spacing: 10) {
            VStack(alignment: .leading, spacing: 5) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(chain.name).font(.headline).foregroundStyle(RackLook.fg)
                    Text(RackText.zone(chain)).font(.caption.monospaced()).foregroundStyle(RackLook.muted)
                    if chain.mute { Text("muted").font(.caption2.monospaced()).foregroundStyle(RackLook.soundInk) }
                    if chain.solo { Text("solo").font(.caption2.monospaced()).foregroundStyle(RackLook.live) }
                }
                if chain.devices.isEmpty {
                    Text("No instrument yet").font(.subheadline).foregroundStyle(RackLook.muted)
                } else {
                    HStack(spacing: 5) {
                        ForEach(Array(chain.devices.enumerated()), id: \.element.id) { i, d in
                            if i > 0 { Text("›").foregroundStyle(RackLook.muted) }
                            KindDot(kind: d.kind)
                            Text(d.name).fontWeight(d.kind == "instrument" ? .semibold : .regular)
                                .foregroundStyle(d.bypass ? RackLook.muted : (d.kind == "instrument" ? RackLook.fg : RackLook.soft))
                                .strikethrough(d.bypass)
                        }
                    }
                    .font(.subheadline).lineLimit(1)
                }
            }
            Spacer(minLength: 4)
            RackMeter(level: chain.mute ? 0 : level)
        }
        .padding(.vertical, 6)
        .opacity(chain.mute ? 0.6 : 1)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(RackText.spoken(chain) + (held > 0 ? ", \(held) keys held" : ""))
    }
}

// ---- the chain you play --------------------------------------------------------------------------------------

struct ChainDetail: View {
    let store: RackStore
    let chain: RackChain
    @Binding var adding: AddTarget?
    @Binding var settings: RackChain?
    @State private var shown: Int?          // the device whose panel shows (its id); the instrument first
    @State private var sounds = false
    @State private var gain = 0.0
    @State private var pan = 0.0

    private var device: RackDevice? { chain.devices.first { $0.id == shown } ?? chain.instrument ?? chain.devices.first }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                header
                path
                if let d = device { panel(d) } else { empty }
                level
            }
            .padding(.horizontal, 24)
            .padding(.vertical, 20)
        }
        .background(RackLook.ground)
        .navigationTitle(chain.name)
        .navigationBarTitleDisplayMode(.inline)
        .onAppear { gain = chain.gainDb; pan = chain.pan }
        .onChange(of: chain) { _, c in gain = c.gainDb; pan = c.pan }
        .onChange(of: chain.id) { _, _ in shown = nil; sounds = false }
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
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 10) {
                addButton(.midi, "Add a MIDI effect")
                ForEach(chain.devices) { d in
                    DeviceCard(device: d, maker: store.modules.first { $0.module == d.module }?.maker,
                               shown: d.id == device?.id)
                        .onTapGesture { shown = d.id; sounds = false }
                        .contextMenu { deviceMenu(d) }
                    if d.id != chain.devices.last?.id { Image(systemName: "arrow.right").foregroundStyle(RackLook.muted).accessibilityHidden(true) }
                }
                if chain.instrument == nil { addButton(.sound, "Choose an instrument") }
                addButton(.audio, "Add an audio effect")
            }
            .padding(.vertical, 2)
        }
    }

    private func addButton(_ k: RackKind, _ label: String) -> some View {
        Button { adding = .device(chain.id, k) } label: {
            VStack(spacing: 4) {
                Image(systemName: "plus").font(.title3)
                Text(k.title).font(.caption2.monospaced())
            }
            .frame(width: k == .sound ? 120 : 64, height: 76)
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

    private func panel(_ d: RackDevice) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Text(d.name).font(.title3.weight(.bold))
                if let s = d.sound, !s.isEmpty { Text(s).font(.subheadline).foregroundStyle(RackLook.soft) }
                Spacer()
                Picker("Show", selection: $sounds) {
                    Text("Panel").tag(false)
                    Text("Sounds").tag(true)
                }
                .pickerStyle(.segmented).frame(width: 200)
            }
            if d.n >= 0 {
                PanelView(device: d.n, sounds: sounds, name: d.name)
                    .aspectRatio(6, contentMode: .fit)
                    .background(RackLook.screen, in: RoundedRectangle(cornerRadius: 10))
                    .id(d.n)
            } else {
                RoundedRectangle(cornerRadius: 10).fill(RackLook.screen).aspectRatio(6, contentMode: .fit)
                    .overlay { Label("Loading \(d.name)…", systemImage: "hourglass").foregroundStyle(.white.opacity(0.7)) }
            }
            Text("Touch its controls as you would a hardware panel; its pages, sounds and Pung's modulation are in it. A controller mapped by the host turns its first eight controls.")
                .font(.footnote).foregroundStyle(RackLook.muted)
        }
        .padding(14)
        .background(RackLook.panel, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.line))
    }

    private var empty: some View {
        Button { adding = .device(chain.id, .sound) } label: {
            VStack(spacing: 10) {
                Image(systemName: "pianokeys").font(.largeTitle)
                Text("Choose an instrument for \(chain.name)").font(.headline)
                Text("Its panel shows here, at the whole width.").font(.subheadline).foregroundStyle(RackLook.muted)
            }
            .frame(maxWidth: .infinity, minHeight: 180)
            .background(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.line2, style: StrokeStyle(lineWidth: 1.5, dash: [6, 5])))
        }
        .buttonStyle(.plain)
    }

    private var level: some View {
        HStack(spacing: 18) {
            Text("Level").font(.subheadline).foregroundStyle(RackLook.muted)
            DetentSlider(value: $gain, range: -60...12, detent: 0, label: "\(chain.name) level", text: RackText.db) { v in
                Task { await store.set(chain.id, ["gain_db": v]) }
            }
            Text(RackText.db(gain)).font(.caption.monospaced()).frame(width: 64, alignment: .leading)
            Text("Pan").font(.subheadline).foregroundStyle(RackLook.muted)
            DetentSlider(value: $pan, range: -1...1, detent: 0, label: "\(chain.name) pan", text: RackText.pan) { v in
                Task { await store.set(chain.id, ["pan": v]) }
            }
            .frame(width: 140)
            Text(RackText.pan(pan)).font(.caption.monospaced()).frame(width: 34, alignment: .leading)
            Toggle("M", isOn: Binding(get: { chain.mute }, set: { v in Task { await store.set(chain.id, ["mute": v]) } }))
                .toggleStyle(.button).accessibilityLabel("Mute \(chain.name)")
            Toggle("S", isOn: Binding(get: { chain.solo }, set: { v in Task { await store.set(chain.id, ["solo": v]) } }))
                .toggleStyle(.button).accessibilityLabel("Solo \(chain.name)")
        }
        .padding(.horizontal, 16).padding(.vertical, 12)
        .background(RackLook.panel, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.line))
    }
}

struct DeviceCard: View {
    let device: RackDevice
    let maker: String?
    let shown: Bool
    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(RackLook.kindTitle(device.kind).uppercased()).font(.caption2.monospaced()).tracking(1)
                .foregroundStyle(RackLook.kind(device.kind))
            Text(device.name).font(.headline).lineLimit(1).strikethrough(device.bypass)
            if let maker, !maker.isEmpty {
                Text("Made by \(maker)").font(.caption).foregroundStyle(RackLook.muted).lineLimit(1)
            }
        }
        .padding(.horizontal, 12)
        .frame(width: 184, height: 76, alignment: .leading)
        .background(shown && device.kind == "instrument" ? RackLook.soundBack : RackLook.raise, in: RoundedRectangle(cornerRadius: 12))
        .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(shown ? RackLook.kind(device.kind) : RackLook.line, lineWidth: shown ? 2 : 1))
        .opacity(device.bypass ? 0.55 : 1)
        .contentShape(RoundedRectangle(cornerRadius: 12))
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityHint("Shows its panel. Touch and hold for more.")
    }
}

// ---- the mixer ---------------------------------------------------------------------------------------------------

struct MixerView: View {
    let store: RackStore
    var body: some View {
        List {
            Section {
                ForEach(store.chains) { c in MixerRow(store: store, chain: c, level: store.levels[c.id] ?? 0) }
            }
            if let m = store.doc?.master {
                Section {
                    MasterRow(store: store, master: m, level: store.masterLevel)
                }
            }
        }
        .navigationTitle("Mixer")
    }
}

struct MixerRow: View {
    let store: RackStore
    let chain: RackChain
    let level: Double
    @State private var gain = 0.0
    @State private var pan = 0.0
    var body: some View {
        HStack(spacing: 14) {
            VStack(alignment: .leading, spacing: 5) {
                Text(chain.name).font(.headline)
                HStack(spacing: 4) { ForEach(chain.devices) { KindDot(kind: $0.kind) } }
            }
            .frame(width: 140, alignment: .leading)
            DetentSlider(value: $gain, range: -60...12, detent: 0, label: "\(chain.name) level", text: RackText.db) { v in
                Task { await store.set(chain.id, ["gain_db": v]) }
            }
            Text(RackText.db(gain)).font(.caption.monospaced()).frame(width: 60, alignment: .leading)
            DetentSlider(value: $pan, range: -1...1, detent: 0, label: "\(chain.name) pan", text: RackText.pan) { v in
                Task { await store.set(chain.id, ["pan": v]) }
            }
            .frame(width: 110)
            Text(RackText.pan(pan)).font(.caption.monospaced()).frame(width: 34, alignment: .leading)
            RackMeter(level: chain.mute ? 0 : level, height: 34)
            Toggle("M", isOn: Binding(get: { chain.mute }, set: { v in Task { await store.set(chain.id, ["mute": v]) } }))
                .toggleStyle(.button).accessibilityLabel("Mute \(chain.name)")
            Toggle("S", isOn: Binding(get: { chain.solo }, set: { v in Task { await store.set(chain.id, ["solo": v]) } }))
                .toggleStyle(.button).accessibilityLabel("Solo \(chain.name)")
        }
        .padding(.vertical, 8)
        .opacity(chain.mute ? 0.6 : 1)
        .onAppear { gain = chain.gainDb; pan = chain.pan }
        .onChange(of: chain) { _, c in gain = c.gainDb; pan = c.pan }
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
            .frame(width: 140, alignment: .leading)
            DetentSlider(value: $gain, range: -60...12, detent: 0, label: "Master level", text: RackText.db) { v in
                Task { await store.setMaster(["gain_db": v]) }
            }
            Text(RackText.db(gain)).font(.caption.monospaced()).frame(width: 60, alignment: .leading)
            RackMeter(level: level, height: 34)
            Toggle("Limiter", isOn: Binding(get: { master.limiter == true }, set: { v in Task { await store.setMaster(["limiter": v]) } }))
                .toggleStyle(.button)
        }
        .padding(.vertical, 8)
        .onAppear { gain = master.gainDb }
        .onChange(of: master) { _, m in gain = m.gainDb }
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
                || ($0.maker ?? "").localizedCaseInsensitiveContains(search) || ($0.tags ?? "").localizedCaseInsensitiveContains(search) }
    }

    var body: some View {
        NavigationStack {
            List(list) { m in
                Button { pick(m) } label: {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(alignment: .firstTextBaseline, spacing: 8) {
                            Text(m.name).font(.headline).foregroundStyle(RackLook.fg)
                            if let maker = m.maker, !maker.isEmpty { Text("Made by \(maker)").font(.caption).foregroundStyle(RackLook.muted).lineLimit(1) }
                        }
                        RackPicture(module: m.module).frame(maxWidth: 360, alignment: .leading)
                    }
                    .padding(.vertical, 4)
                }
                .accessibilityLabel("\(m.name)\(m.maker.map { ", made by \($0)" } ?? "")")
            }
            .overlay { if list.isEmpty { ContentUnavailableView.search(text: search) } }
            .searchable(text: $search, prompt: "Search \(store.modules.filter { $0.kind == kind.rawValue }.count) \(kind.title.lowercased()) instruments")
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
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
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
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

// ---- waiting and what was refused ------------------------------------------------------------------------------

/// Pung starts a moment after the plugin or the app (it lays its instruments out): said, never a blank window
struct RackWaiting: View {
    var body: some View {
        VStack(spacing: 14) {
            ProgressView().controlSize(.large)
            Text("Pung is starting").font(.headline)
            Text("Its instruments are being made ready. The first time takes a little longer.")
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
                Label { Text(d + "…") } icon: { ProgressView() }
            } else if let p = store.problem {
                Label(p, systemImage: "exclamationmark.triangle").foregroundStyle(RackLook.warn)
                    .onTapGesture { store.problem = nil }
            }
        }
        .font(.subheadline)
        .padding(.horizontal, 16).padding(.vertical, 10)
        .background(.regularMaterial, in: Capsule())
        .padding(.bottom, 16)
        .opacity(store.doing == nil && store.problem == nil ? 0 : 1)
        .animation(.easeInOut(duration: 0.2), value: store.doing)
        .animation(.easeInOut(duration: 0.2), value: store.problem)
    }
}
