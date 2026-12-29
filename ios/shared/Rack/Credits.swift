import SwiftUI

// Who made an instrument, said the same way wherever one is shown (the owner, 2026-12-22, from a mockup): the line
// "Created by X · brought over by Y" under its name, and the sheet a press on it opens, everybody by what they did. The
// words of core's src/web/credits.js, which says the same on Pung's own page and on pung.live: change one, change all
// (Android: rack/Credits.kt). Who did what comes with the Rack's list of instruments (src/credits.go), which knows it
// without a catalog and without a network. The Acknowledgments, everybody at once, are on Pung's page under Setup.

struct RackCredit: Decodable, Hashable {
    let name: String
    let roles: [String]
    let of: String?      // what of it is theirs, where it is not the whole ("the rim shot")
}

extension RackModule {
    func credited(_ role: String) -> [RackCredit] { (credits ?? []).filter { $0.roles.contains(role) } }

    /// the line, its names set apart; nothing where nobody is named
    var madeBy: AttributedString? {
        let made = credited("created"), port = credited("brought").filter { !made.contains($0) }
        func names(_ s: [String]) -> AttributedString {
            var out = AttributedString()
            for (i, n) in s.enumerated() {
                if i > 0 { out += AttributedString(", ") }
                var one = AttributedString(n)
                one.font = .caption.weight(.semibold)
                one.foregroundColor = RackLook.soft
                out += one
            }
            return out
        }
        if !made.isEmpty {
            return AttributedString("Created by ") + names(made.map(\.name)) + (port.isEmpty ? AttributedString() : AttributedString(" · brought over by ") + names(port.map(\.name)))
        }
        if !port.isEmpty { return AttributedString("By ") + names(port.map(\.name)) }
        if let maker, !maker.isEmpty { return AttributedString("By ") + names([maker]) }
        return nil
    }
    var madeByText: String? { madeBy.map { String($0.characters) } }

    /// (said where it is true: an instrument somebody else created)
    var thanks: String? { credited("created").contains { $0.name != "rgeissen" } ? "Thank you. Pung plays their work; it did not make it." : nil }
}

/// the line as words alone, where the whole tile is one press already
struct CreditWords: View {
    let module: RackModule?
    var body: some View {
        if let line = module?.madeBy {
            Text(line).font(.caption).foregroundStyle(RackLook.muted).fixedSize(horizontal: false, vertical: true)
        }
    }
}

/// the line; a press on it opens everybody who worked on it
struct CreditLine: View {
    let module: RackModule?
    @State private var open = false
    var body: some View {
        if let module, module.madeBy != nil {
            Button { open = true } label: {
                CreditWords(module: module).multilineTextAlignment(.leading)
                    .padding(.vertical, 6).contentShape(Rectangle())
            }
            .buttonStyle(.borderless)
            .accessibilityLabel(module.madeByText ?? "")
            .accessibilityHint("Shows everybody who worked on \(module.name).")
            .accessibilityIdentifier("credits.\(module.module)")
            .sheet(isPresented: $open) { CreditSheet(module: module) }
        }
    }
}

struct CreditSheet: View {
    let module: RackModule
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL

    private static let roles = [("created", "Created by"), ("brought", "Brought over by"), ("refined", "Refined by"), ("interface", "Screens by")]
    /// inside another app (AUM) nothing outside can be opened: the names alone
    private static let mayLeave = !Bundle.main.bundlePath.hasSuffix(".appex")

    var body: some View {
        NavigationStack {
            List {
                ForEach(Self.roles, id: \.0) { role, says in
                    let who = module.credited(role)
                    if !who.isEmpty {
                        Section { ForEach(who, id: \.self) { person($0, role) } } header: { Text(says).foregroundStyle(RackLook.muted) }   // (iOS's own grey is 3.4 : 1 on a light sheet)
                    }
                }
                if (module.credits ?? []).isEmpty, let m = module.maker { Section { Text(m) } header: { Text("Its author").foregroundStyle(RackLook.muted) } }
                Section {
                    if let l = module.license, !l.isEmpty { LabeledContent("Licence", value: l) }
                    if let v = module.version, !v.isEmpty { LabeledContent("Version", value: v) }
                    if module.page == true, let url = URL(string: "https://pung.live/instruments/\(module.module)/") {
                        if Self.mayLeave {
                            Button { openURL(url) } label: {
                                HStack { Text("Licence and source code").foregroundStyle(RackLook.fg); Spacer(); Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(RackLook.muted).accessibilityHidden(true) }.contentShape(Rectangle())
                            }.accessibilityHint("Opens its page on pung.live.")
                        } else { Text("Licence and source code: \(url.absoluteString)").font(.footnote).textSelection(.enabled) }
                    }
                } footer: {
                    VStack(alignment: .leading, spacing: 6) {
                        if let n = module.creditNote, !n.isEmpty { Text("It stands \(n).") }
                        if let t = module.thanks { Text(t) }
                    }.foregroundStyle(RackLook.muted)
                    .font(.footnote).padding(.top, 4)
                }
            }
            .navigationTitle(module.name)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() }.accessibilityIdentifier("credits.done") } }
        }
        .tint(RackLook.sound)
        .presentationDetents([.medium, .large])
        .presentationBackground(RackLook.ground)   // (names are read here: nothing shows through)
    }

    @ViewBuilder private func person(_ c: RackCredit, _ role: String) -> some View {
        let name = VStack(alignment: .leading, spacing: 2) {
            Text(c.name).font(.body.weight(.semibold)).foregroundStyle(RackLook.fg)
            if role == "created", let of = c.of, !of.isEmpty { Text(of).font(.footnote).foregroundStyle(RackLook.muted) }
        }
        if Self.mayLeave, let url = page(c.name) {
            Button { openURL(url) } label: {
                HStack { name; Spacer(); Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(RackLook.muted).accessibilityHidden(true) }
                    .contentShape(Rectangle())
            }
            .accessibilityHint("Opens their page on pung.live.")
        } else {
            name
        }
    }

    private func page(_ name: String) -> URL? {
        var c = URLComponents(string: "https://pung.live/maker.html")
        c?.queryItems = [URLQueryItem(name: "m", value: name)]
        return c?.url
    }
}
