// The app's sections down its left edge (the owner, 2026-12-20, on build 7: "can we allow the left selection bar to be
// just icons if minimized?"). Open, each section with its icon and its name; folded, a rail of icons alone and the
// section beside it gains the width. iPadOS's own adaptive sidebar folds into a bar across the top instead, which is
// why the app draws its own. The choice is the player's and kept (AppRoot, "pung.sections.open"); ⌃⌘S folds and opens
// it as it does iPadOS's sidebar, ⌘1 to ⌘6 choose a section.
import SwiftUI

struct SectionRail: View {
    @Binding var tab: AppRoot.Tab
    @Binding var open: Bool
    /// the app's Rack: the mark's dot turns with its level and rides while it works (PungBrand.swift)
    var store: RackStore? = nil
    @ObservedObject private var sync = SyncMonitor.shared
    @Environment(\.dynamicTypeSize) private var size
    /// at the accessibility text sizes the rail is icons alone, its names shown large when an icon is held (as iOS's own
    /// tab bars do): the names at that size took the Rack's room and pushed its bar out of the window (build 8's test)
    private var names: Bool { open && !size.isAccessibilitySize }

    static let rackSymbol = "square.stack.3d.up"
    struct Item { let tab: AppRoot.Tab; let title: String; let symbol: String; let key: String }
    /// in the order of Pung's own page on every deployment, with the Rack after Live (docs/PUNG-IOS.md, 5a)
    static let items: [Item] = [Item(tab: .page(.live), title: PageSection.live.title, symbol: PageSection.live.symbol, key: "live"),
                                Item(tab: .rack, title: "Rack", symbol: rackSymbol, key: "rack")]
        + [PageSection.instruments, .presets, .stacks, .setup].map { Item(tab: .page($0), title: $0.title, symbol: $0.symbol, key: $0.rawValue) }

    var body: some View {
        VStack(alignment: names ? .leading : .center, spacing: 4) {
            // Pung's head: the logo where the rail is open, the mark alone where it is folded (the mockups' "Every day")
            if names {
                HStack(alignment: .center, spacing: 0) {
                    head.padding(.leading, 12)
                    Spacer(minLength: 8)
                    if !size.isAccessibilitySize { fold }
                }
                .padding(.bottom, 10)
            } else {
                VStack(spacing: 6) {
                    head
                    if !size.isAccessibilitySize { fold }
                }
                .frame(maxWidth: .infinity)
                .padding(.bottom, 6)
            }
            ForEach(Array(Self.items.enumerated()), id: \.element.key) { i, it in row(it, number: i + 1) }
            Spacer(minLength: 0)
            // System, Light or Dark, for the app and every Pung Rack in a host (Appearance.swift; the owner, 2026-12-20)
            RackLook.line.frame(height: 1).padding(.horizontal, 6).padding(.bottom, 4).accessibilityHidden(true)
            AppearanceMenu(names: names)
        }
        .padding(.horizontal, names ? 12 : 10).padding(.vertical, 10)
        .frame(minWidth: names ? 200 : 72, maxWidth: names ? nil : 72)
        .fixedSize(horizontal: true, vertical: false)
        .frame(maxHeight: .infinity, alignment: .top)
        .background(RackLook.panel.ignoresSafeArea())
        .overlay(alignment: .trailing) { Rectangle().fill(RackLook.line).frame(width: 1).ignoresSafeArea() }
    }

    private var fold: some View {
        Button { withAnimation(.snappy(duration: 0.25)) { open.toggle() } } label: {
            Image(systemName: "sidebar.left").font(.title3).frame(width: 44, height: 44).contentShape(Rectangle())
        }
        .buttonStyle(.plain).foregroundStyle(RackLook.soft)
        .keyboardShortcut("s", modifiers: [.control, .command])
        .accessibilityLabel(open ? "Fold the sections to icons" : "Show the sections' names")
        .accessibilityIdentifier("section.fold")
        .help(open ? "Fold to icons" : "Show names")
    }

    /// the dot is alive (the mockups' "The dot is alive"): turned down the bowl by the Rack's level, riding while Pung
    /// works (waking, adding, bringing files in), dim while one of the player's other Pungs is out of reach
    private var turn: Double { (store?.masterLevel ?? 0).squareRoot() }
    private var working: Bool { (store.map { !$0.ready || $0.doing != nil } ?? false) || sync.doing != nil }
    private var dim: Bool { sync.registered && sync.on && sync.symbol == "exclamationmark.icloud" }

    @ViewBuilder private var head: some View {
        Group {
            if names {
                PungRailLogo(turn: turn, working: working, dim: dim).frame(height: 26)
            } else {
                PungMark(size: 34, turn: turn, working: working, dim: dim)
            }
        }
        .frame(minHeight: 44)
        .accessibilityElement()
        .accessibilityLabel("Pung")
        .accessibilityValue(working ? "working" : dim ? "one of your Pungs is out of reach" : "")
        .accessibilityIdentifier("rail.mark")
    }

    private func row(_ it: Item, number: Int) -> some View {
        let sel = tab == it.tab
        return Button { tab = it.tab } label: {
            HStack(spacing: 14) {
                Image(systemName: it.symbol).font(.title3).dynamicTypeSize(...DynamicTypeSize.xxxLarge).frame(width: 30)
                if names {
                    Text(it.title).font(.body.weight(sel ? .semibold : .regular)).fixedSize()   // (whole, always: the rail grows with the text)
                }
            }
            .foregroundStyle(sel ? RackLook.sound : RackLook.fg)
            .padding(.horizontal, names ? 12 : 0)
            .frame(maxWidth: .infinity, minHeight: 50, alignment: names ? .leading : .center)
            .background(sel ? RackLook.raise2 : .clear, in: RoundedRectangle(cornerRadius: 12))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .keyboardShortcut(KeyEquivalent(Character(String(number))), modifiers: .command)
        .help(it.title)
        .accessibilityShowsLargeContentViewer { Label(it.title, systemImage: it.symbol) }
        .accessibilityLabel(it.title)
        .accessibilityAddTraits(sel ? .isSelected : [])
        .accessibilityIdentifier("section.\(it.key)")
    }
}

/// Appearance, where a player finds it: a row like the sections' (its symbol, and its words where the rail has them);
/// a press opens the three, and under them how the instruments' faceplates go in the light (Appearance.swift; the owner,
/// 2026-12-20 and 22)
struct AppearanceMenu: View {
    @AppStorage(PungAppearance.key, store: PungAppearance.store) private var choice = PungAppearance.system
    @ObservedObject private var look = PungLook.shared
    var names = true

    var body: some View {
        Menu {
            Picker("Appearance", selection: $choice) {
                ForEach(PungAppearance.allCases) { Label($0.title, systemImage: $0.symbol).tag($0) }
            }
            .pickerStyle(.inline)
            Picker("Faceplates in light mode", selection: $look.faceplates) {   // (iOS shows no heading over it: its words say it)
                ForEach(PungFaceplates.allCases) { Label($0.title, systemImage: $0.symbol).tag($0) }
            }
            .pickerStyle(.inline)
            Picker("Instruments with a place of their own", selection: $look.places) {
                ForEach(PungPlaces.allCases) { Label($0.title, systemImage: $0.symbol).tag($0) }
            }
            .pickerStyle(.inline)
        } label: {
            HStack(spacing: 14) {
                Image(systemName: choice.symbol).font(.title3).dynamicTypeSize(...DynamicTypeSize.xxxLarge).frame(width: 30)
                if names {
                    Text("Appearance").font(.body).fixedSize()
                    Spacer(minLength: 8)
                    Text(choice.title).font(.subheadline).foregroundStyle(RackLook.muted).fixedSize()
                }
            }
            .foregroundStyle(RackLook.fg)
            .padding(.horizontal, names ? 12 : 0)
            .frame(maxWidth: .infinity, minHeight: 50, alignment: names ? .leading : .center)
            .contentShape(Rectangle())
        }
        .menuOrder(.fixed)   // (it opens upwards here: the mode stays on top all the same)
        .accessibilityLabel("Appearance")
        .accessibilityValue(choice.title)
        .accessibilityIdentifier("section.appearance")
        .accessibilityShowsLargeContentViewer { Label("Appearance: \(choice.title)", systemImage: choice.symbol) }
        .onChange(of: choice) { _, a in applyAppearance(a) }
    }
}

/// the player's appearance on every window of the app
@MainActor func applyAppearance(_ a: PungAppearance = PungAppearance.current) {
    for scene in UIApplication.shared.connectedScenes {
        for w in (scene as? UIWindowScene)?.windows ?? [] { w.overrideUserInterfaceStyle = a.style }
    }
}
