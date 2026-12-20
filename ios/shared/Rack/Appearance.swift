// Appearance on an iPad: System, Light or Dark (the owner, 2026-12-20: "the app also has no button to switch between
// themes or stay with the system"). One choice for the whole of the iPad's Pung: kept in the App Group's defaults, so
// the app and every Pung Rack in a host (GarageBand, AUM) look the same. System is the default and stays the iPad's
// own setting. The choice is put on the windows themselves (overrideUserInterfaceStyle), so SwiftUI, UIKit and the
// web sections inside the app (WKWebView answers prefers-color-scheme from it) all follow at once.
// Pung's page on a Push or a computer has the same three-way choice in its bar (src/web/app.js).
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
