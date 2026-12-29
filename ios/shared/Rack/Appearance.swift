// Appearance on an iPad: System, Light or Dark (the owner, 2026-12-20: "the app also has no button to switch between
// themes or stay with the system"). One choice for the whole of the iPad's Pung: kept in the App Group's defaults, so
// the app and every Pung Rack in a host (GarageBand, AUM) look the same. System is the default and stays the iPad's
// own setting. The choice is put on the windows themselves (overrideUserInterfaceStyle), so SwiftUI, UIKit and the
// web sections inside the app (WKWebView answers prefers-color-scheme from it) all follow at once.
// Pung's page on a Push or a computer has the same three-way choice in its bar (src/web/app.js).
//
// And with it, how the instruments' faceplates go in the light (the owner, 2026-12-22: "keep that optional ... with the
// mode itself"): light with it, which is how it begins ("if we draw pictures in light we should also use
// light themed faceplates"), or as their makers drew them (src/striplight.go).
import SwiftUI
import UIKit

enum PungAppearance: String, CaseIterable, Identifiable {
    case system, light, dark

    static let key = "pung.appearance"
    static var store: UserDefaults { UserDefaults(suiteName: "group.live.pung") ?? .standard }
    static var current: PungAppearance { PungAppearance(rawValue: store.string(forKey: key) ?? "") ?? .system }

    var id: String { rawValue }
    var title: String {
        switch self { case .system: "System"; case .light: "Light"; case .dark: "Dark" }
    }
    var symbol: String {
        switch self { case .system: "circle.lefthalf.filled"; case .light: "sun.max"; case .dark: "moon" }
    }
    var style: UIUserInterfaceStyle {
        switch self { case .system: .unspecified; case .light: .light; case .dark: .dark }
    }

    /// on the plugin's own view and what it holds, never on the host's window (the app puts it on all of its scenes:
    /// applyAppearance in SectionRail.swift)
    @MainActor static func apply(_ a: PungAppearance = current, to view: UIView) {
        view.overrideUserInterfaceStyle = a.style
    }
}

/// the instruments' faceplates on a light page
enum PungFaceplates: String, CaseIterable, Identifiable {
    case made, light

    static let key = "pung.faceplates"
    static var current: PungFaceplates { PungFaceplates(rawValue: PungAppearance.store.string(forKey: key) ?? "") ?? .light }

    var id: String { rawValue }
    var title: String { self == .made ? "Original faceplates" : "Light faceplates" }
    var symbol: String { self == .made ? "paintbrush.pointed" : "sun.max" }
}

/// the colours of an instrument whose maker gave it a place's (push.theme({place})): its own, or Pung's, for all of them
/// at once (the owner, 2026-12-27: "we should always have a switch for our traditional pung colors"; 2026-12-29: Pung's are the default)
enum PungPlaces: String, CaseIterable, Identifiable {
    case pung, own

    static let key = "pung.colours"
    static var current: PungPlaces { PungPlaces(rawValue: PungAppearance.store.string(forKey: key) ?? "") ?? .pung }

    var id: String { rawValue }
    var title: String { self == .own ? "Instruments in their own colours" : "Instruments in Pung's colours" }
    var symbol: String { self == .own ? "paintpalette" : "circle.grid.2x2" }
}

/// the choice as the views have it: one for the process, read again when a host shows the plugin's window (another
/// process may have changed it meanwhile)
@MainActor
final class PungLook: ObservableObject {
    static let shared = PungLook()
    @Published var faceplates = PungFaceplates.current {
        didSet { if faceplates != PungFaceplates.current { PungAppearance.store.set(faceplates.rawValue, forKey: PungFaceplates.key) } }
    }
    @Published var places = PungPlaces.current {
        didSet { if places != PungPlaces.current { PungAppearance.store.set(places.rawValue, forKey: PungPlaces.key) } }
    }
    func read() { if places != PungPlaces.current { places = PungPlaces.current }; if faceplates != PungFaceplates.current { faceplates = PungFaceplates.current } }
}
