// An instrument's own panel in the Rack: Pung's one drawing of it (src/web/window.js replaying Pung's view; CLAUDE.md:
// "never decide anything about an instrument in the window's script"), the same on a Push, a Mac and here. It is a page of
// strips, one for each compartment the player chose, under a bar to choose them with (src/web/strips.js, src/strips.go);
// its sounds stand in their place (the one sound browser). Touch drives it as a pointer does. How tall it is the page
// says; the list of compartments it asks for comes in a popover, and what can be undone is said below (UndoToast).
import SwiftUI
import UIKit
import WebKit

struct PanelView: View {
    let device: Int
    var sounds = false
    let name: String
    /// a compartment was hidden, or another choice made that can be taken back
    var undo: (StripUndo) -> Void = { _ in }
    @ObservedObject private var look = PungLook.shared
    @State private var drawn = false
    @State private var height: CGFloat?      // the page's own, once it has said it
    @State private var list = PanelList()    // what the list has to say to the strips' page
    @State private var adding: CGRect?       // the list of compartments, from the button at this place in the page

    var body: some View {
        ZStack {
            PanelWeb(device: device, sounds: sounds, plates: look.faceplates == .light, places: look.places == .own, drawn: $drawn, height: $height, adding: $adding, list: list, undo: undo)
                .popover(isPresented: Binding(get: { adding != nil }, set: { if !$0 { adding = nil } }),
                         attachmentAnchor: .rect(.rect(adding ?? .zero)), arrowEdge: .top) {
                    CompartmentsWeb(device: device, plates: look.faceplates == .light) { list.maker($0) }
                        .frame(minWidth: 320, idealWidth: 404, minHeight: 320, idealHeight: 560)
                        .background(RackLook.panel)
                }
            if !drawn {   // (Pung makes the device and draws its first frame: a moment, said)
                // (in place of iOS's spinner, where the panel will be: the mark's dot rides while Pung wakes it)
                Label { Text("Waking \(name)…") } icon: { PungWait(size: 20) }
                    .font(.subheadline).foregroundStyle(RackLook.muted)
            }
        }
        .modifier(PanelHeight(height: height))
        .onChange(of: device) { _, _ in drawn = false; height = nil; adding = nil }
    }
}

/// as tall as the page is; until it has said so, one strip and the bar over it
private struct PanelHeight: ViewModifier {
    let height: CGFloat?
    func body(content: Content) -> some View {
        if let height { content.frame(maxWidth: .infinity).frame(height: height) } else { content.aspectRatio(4.6, contentMode: .fit) }
    }
}

/// what was done to the strips that can be taken back, and how
struct StripUndo: Identifiable {
    let id = UUID()
    let text: String
    let back: () -> Void
}

/// what was done, and the way back, for six seconds (over the chain's view, wherever it is scrolled to)
struct UndoToast: View {
    @Binding var undo: StripUndo?
    @Environment(\.accessibilityReduceMotion) private var still
    var body: some View {
        ZStack {
            if let u = undo {
                HStack(spacing: 12) {
                    Text(u.text).font(.subheadline).foregroundStyle(.white)
                    Button("Undo") { u.back(); undo = nil }
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(Color(red: 0.10, green: 0.06, blue: 0.015))
                        .padding(.horizontal, 15).frame(minHeight: 34)
                        .background(Color(red: 1, green: 0.541, blue: 0.122), in: Capsule())
                        .contentShape(Rectangle().inset(by: -6))
                        .buttonStyle(.plain)
                }
                .padding(.leading, 18).padding(.trailing, 7).padding(.vertical, 6)
                .background(Color(red: 0.09, green: 0.094, blue: 0.102), in: Capsule())
                .overlay(Capsule().strokeBorder(.white.opacity(0.14)))
                .shadow(color: .black.opacity(0.35), radius: 14, y: 6)
                .padding(.bottom, 18)
                .transition(still ? .opacity : .move(edge: .bottom).combined(with: .opacity))
                .accessibilityElement(children: .contain)
                .task(id: u.id) {
                    AccessibilityNotification.Announcement(u.text).post()
                    try? await Task.sleep(for: .seconds(UIAccessibility.isVoiceOverRunning ? 20 : 6))
                    if !Task.isCancelled, undo?.id == u.id { undo = nil }
                }
            }
        }
        .animation(.snappy(duration: 0.25), value: undo?.id)
    }
}

/// what Save did and the buttons that follow, both in Pung's words (the page's are src/web/save.js), for nine seconds,
/// or three and a half where none follow (longer with VoiceOver)
struct SavedToast: View {
    let store: RackStore
    @State private var naming: SavedSound?
    @Environment(\.accessibilityReduceMotion) private var still
    var body: some View {
        ZStack {
            if let s = store.saved {
                HStack(spacing: 6) {
                    Text(s.says).font(.subheadline).foregroundStyle(.white).padding(.trailing, s.next.isEmpty ? 11 : 6)
                        .onTapGesture { store.saved = nil }   // (a press on the words sends them away)
                        .accessibilityIdentifier("sound.saved")
                    ForEach(s.next, id: \.does) { b in
                        if b.does == "undo" {
                            Button(b.says) { act(b.does, s) }
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(Color(red: 0.10, green: 0.06, blue: 0.015))
                                .padding(.horizontal, 15).frame(minHeight: 34)
                                .background(Color(red: 1, green: 0.541, blue: 0.122), in: Capsule())
                                .contentShape(Rectangle().inset(by: -6))
                                .buttonStyle(.plain)
                        } else {
                            Button(b.says) { act(b.does, s) }.font(.subheadline.weight(.semibold)).foregroundStyle(.white)
                                .padding(.horizontal, 10).frame(minHeight: 34).contentShape(Rectangle().inset(by: -6)).buttonStyle(.plain)
                        }
                    }
                }
                .padding(.leading, 18).padding(.trailing, 7).padding(.vertical, 6).frame(minHeight: 46)
                .background(Color(red: 0.09, green: 0.094, blue: 0.102), in: Capsule())
                .overlay(Capsule().strokeBorder(.white.opacity(0.14)))
                .shadow(color: .black.opacity(0.35), radius: 14, y: 6)
                .padding(.bottom, 18)
                .transition(still ? .opacity : .move(edge: .bottom).combined(with: .opacity))
                .accessibilityElement(children: .contain)
                .task(id: s.id) {
                    AccessibilityNotification.Announcement(s.says).post()
                    try? await Task.sleep(for: .seconds(UIAccessibility.isVoiceOverRunning ? 30 : s.next.isEmpty ? 3.5 : 9))
                    if !Task.isCancelled, store.saved?.id == s.id { store.saved = nil }
                }
            }
        }
        .animation(.snappy(duration: 0.25), value: store.saved?.id)
        .sheet(item: $naming) { s in NameSheet(was: s.name) { to in Task { await store.renameSound(s.n, s.name, to: to) } } }
    }

    private func act(_ what: String, _ s: SavedSound) {
        if what == "rename" { naming = s; store.saved = nil; return }
        Task {
            switch what {
            case "copy": await store.saveSound(s.n, again: true)
            case "both": await store.unsave(s.n, both: true)
            case "undo": await store.unsave(s.n)
            default: break
            }
        }
    }
}

/// from the list of compartments to the page of strips: back to the maker's view, which is said there, with Undo
@MainActor
private final class PanelList {
    weak var web: WKWebView?
    func maker(_ was: [String]) {
        guard let d = try? JSONSerialization.data(withJSONObject: was), let j = String(data: d, encoding: .utf8) else { return }
        web?.evaluateJavaScript("window.pungWindow && window.pungWindow.makers(\(j))")
    }
}

/// the list of an instrument's compartments (src/web/compartments.js), in the popover
private struct CompartmentsWeb: UIViewRepresentable {
    let device: Int
    let plates: Bool
    let maker: ([String]) -> Void
    final class Heard: NSObject, WKScriptMessageHandler {
        let maker: ([String]) -> Void
        init(maker: @escaping ([String]) -> Void) { self.maker = maker }
        func userContentController(_ c: WKUserContentController, didReceive m: WKScriptMessage) {
            guard let b = m.body as? [String: Any], b["op"] as? String == "maker", let was = b["was"] as? [String] else { return }
            maker(was)
        }
    }
    func makeCoordinator() -> Heard { Heard(maker: maker) }
    static func dismantleUIView(_ w: WKWebView, coordinator: Heard) {
        w.configuration.userContentController.removeScriptMessageHandler(forName: "strips")
    }
    func makeUIView(context: Context) -> WKWebView {
        let w = PungScheme.webView(frame: .zero)
        w.backgroundColor = .clear
        w.scrollView.isScrollEnabled = false   // (the page scrolls its list itself)
        w.accessibilityLabel = "Compartments"
        w.configuration.userContentController.add(context.coordinator, name: "strips")
        w.load(URLRequest(url: URL(string: "pung://pung/compartments.html?n=\(device)\(plates ? "&plates=1" : "")")!))
        return w
    }
    func updateUIView(_ w: WKWebView, context: Context) {}
}

private struct PanelWeb: UIViewRepresentable {
    /// the device's number in Pung (RackDevice.n)
    let device: Int
    /// open with its sound list showing
    var sounds = false
    /// the faceplates light too on a light page (Appearance.swift)
    var plates = false
    /// the instruments in the colours of their places, or in Pung's
    var places = true
    @Binding var drawn: Bool
    @Binding var height: CGFloat?
    @Binding var adding: CGRect?
    let list: PanelList
    let undo: (StripUndo) -> Void

    func makeUIView(context: Context) -> WKWebView {
        let w = PungScheme.webView(frame: .zero)
        // the first frame of its stream: the panel is drawn (the overlay that says it is loading goes)
        let first = WKUserScript(source: """
            (function(){ const E = window.EventSource; window.EventSource = function(u, o){ const es = new E(u, o);
              const f = es.addEventListener.bind(es); let told = false;
              es.addEventListener = (t, h, x) => f(t, (ev) => { if (!told) { told = true; webkit.messageHandlers.drawn.postMessage(1); } h(ev); }, x);
              return es; }; window.EventSource.prototype = E.prototype; })();
            """, injectionTime: .atDocumentStart, forMainFrameOnly: true)
        w.configuration.userContentController.addUserScript(first)
        w.configuration.userContentController.add(context.coordinator, name: "drawn")
        w.configuration.userContentController.add(context.coordinator, name: "type")
        w.configuration.userContentController.add(context.coordinator, name: "strips")
        context.coordinator.web = w
        list.web = w
        context.coordinator.keys.web = w
        w.addSubview(context.coordinator.keys)
        w.scrollView.isScrollEnabled = false
        w.scrollView.bounces = false
        w.scrollView.pinchGestureRecognizer?.isEnabled = false   // (a panel does not zoom, by two fingers or two taps: strips.html says the same)
        w.backgroundColor = .clear   // (a strip is a card with round corners of its own: src/strip.go)
        w.accessibilityLabel = "The instrument's panel"
        w.addGestureRecognizer(context.coordinator.holder)
        load(w, context.coordinator)
        return w
    }

    func updateUIView(_ w: WKWebView, context: Context) {
        context.coordinator.of = self
        DispatchQueue.main.async { context.coordinator.holdScrolling(around: w) }
        if context.coordinator.shown != key { load(w, context.coordinator); return }
        // Panel | Sounds: told to the window, which shows the list or the panel whatever it shows now (src/winview.go,
        // "sounds"). Loading the page again with ?sounds=1 pressed Enter, which turns the list the other way: build 5
        // stayed in the list for Panel and closed it for Sounds (2026-12-20)
        if context.coordinator.plates != plates {
            context.coordinator.plates = plates
            w.evaluateJavaScript("window.pungWindow && window.pungWindow.faceplates(\(plates))")
        }
        if context.coordinator.places != places {
            context.coordinator.places = places
            w.evaluateJavaScript("window.pungWindow && window.pungWindow.places(\(places))")
        }
        if context.coordinator.sounds != sounds {
            context.coordinator.sounds = sounds
            w.evaluateJavaScript("window.pungWindow && window.pungWindow.sounds(\(sounds))")
        }
    }

    func makeCoordinator() -> Shown { Shown(of: self) }
    final class Shown: NSObject, WKScriptMessageHandler, UIGestureRecognizerDelegate {
        var shown = ""
        var sounds = false
        var plates = false
        var places = true
        var of: PanelWeb
        weak var web: WKWebView?
        /// a drag that starts on a control is the instrument's: the scroll views around it wait for this one, which
        /// begins with such a drag and takes nothing from the page (it only holds them). Without it, turning a control
        /// scrolled the chain's view with it (the owner on his iPad, build 5, 2026-12-20). From anywhere else on the
        /// strips, which can be taller than the screen, the chain's view scrolls: the page says where its controls are
        let holder = UIPanGestureRecognizer()
        /// what brings the iPad's keyboard up for the sounds' search, and hands the page what it writes
        let keys = TypedKeys()
        private var waiting = Set<ObjectIdentifier>()
        private var held: [CGRect]?      // where a drag is the instrument's (nil: not said yet: everywhere)
        private var chips: CGRect?       // the chips of the bar: a drag along them is theirs, one across them scrolls
        private static func rect(_ q: [NSNumber]) -> CGRect? {
            q.count == 4 ? CGRect(x: q[0].doubleValue, y: q[1].doubleValue, width: q[2].doubleValue, height: q[3].doubleValue) : nil
        }
        func forget() { held = nil; chips = nil }
        init(of: PanelWeb) {
            self.of = of
            super.init()
            holder.cancelsTouchesInView = false
            holder.delaysTouchesBegan = false
            holder.delaysTouchesEnded = false
            holder.delegate = self
        }
        func holdScrolling(around w: UIView) {
            var v = w.superview
            while let s = v {
                if let sv = s as? UIScrollView, !waiting.contains(ObjectIdentifier(sv)) {
                    waiting.insert(ObjectIdentifier(sv))
                    sv.panGestureRecognizer.require(toFail: holder)
                }
                v = s.superview
            }
        }
        func gestureRecognizerShouldBegin(_ g: UIGestureRecognizer) -> Bool {
            guard g === holder, let w = web, let held else { return true }
            let at = holder.location(in: w), gone = holder.translation(in: w)
            let from = CGPoint(x: at.x - gone.x, y: at.y - gone.y)
            if held.contains(where: { $0.contains(from) }) { return true }
            if let chips, chips.contains(from) { return abs(gone.x) > abs(gone.y) }
            return false
        }
        // (the page's own touches go on as they are)
        func gestureRecognizer(_ g: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith o: UIGestureRecognizer) -> Bool { true }
        func userContentController(_ c: WKUserContentController, didReceive m: WKScriptMessage) {
            if m.name == "type" {   // (the search field pressed, or left: src/web/window.js, typing)
                let on = (m.body as? Bool) ?? false
                DispatchQueue.main.async { self.keys.wanted = on }
                return
            }
            if m.name == "strips" { strips(m.body as? [String: Any] ?? [:]); return }
            DispatchQueue.main.async { self.of.drawn = true }
        }
        /// what the page of strips says: how tall it is, that its Add was pressed, what was done that can be undone
        private func strips(_ m: [String: Any]) {
            func n(_ k: String) -> CGFloat { CGFloat((m[k] as? NSNumber)?.doubleValue ?? 0) }
            switch m["op"] as? String {
            case "height":
                let h = n("h")
                if h > 0 { DispatchQueue.main.async { if self.of.height != h { self.of.height = h } } }
            case "add":
                let r = CGRect(x: n("x"), y: n("y"), width: n("w"), height: n("h"))
                DispatchQueue.main.async { self.of.adding = r }
            case "undo":
                let u = StripUndo(text: m["t"] as? String ?? "") { [weak self] in
                    self?.web?.evaluateJavaScript("window.pungWindow && window.pungWindow.undo()")
                }
                DispatchQueue.main.async { self.of.undo(u) }
            case "held":
                held = (m["places"] as? [[NSNumber]] ?? []).compactMap(Self.rect)
                chips = (m["chips"] as? [NSNumber]).flatMap(Self.rect)
            default: break
            }
        }
    }

    static func dismantleUIView(_ w: WKWebView, coordinator: Shown) {
        w.configuration.userContentController.removeScriptMessageHandler(forName: "drawn")   // (it holds the coordinator)
        w.configuration.userContentController.removeScriptMessageHandler(forName: "type")
        w.configuration.userContentController.removeScriptMessageHandler(forName: "strips")
        coordinator.keys.resignFirstResponder()
    }

    private var key: String { "\(device)" }   // (a new device is a new page; its sounds are a switch in it)

    private func load(_ w: WKWebView, _ c: Shown) {
        c.shown = key
        c.forget()
        c.sounds = sounds
        c.plates = plates
        c.places = places
        DispatchQueue.main.async { c.of.drawn = false }
        w.load(URLRequest(url: URL(string: "pung://pung/strips.html?n=\(device)\(sounds ? "&sounds=1" : "")\(plates ? "&plates=1" : "")\(places ? "" : "&places=0")")!))
    }
}

/// The iPad's keyboard for the panel's page: a page's own field gets none here unless one sees it, and the strip draws its
/// search field itself. This view, which nobody sees, is what the keyboard types into; each letter is the page's.
final class TypedKeys: UIView, UIKeyInput {
    weak var web: WKWebView?
    /// the keyboard is wanted: taken at once, and again when the web view has taken the hands back, which it does for
    /// itself just after the touch that asked for it
    var wanted = false {
        didSet {
            guard wanted else { resignFirstResponder(); return }
            for t in [0, 0.12, 0.35] {
                DispatchQueue.main.asyncAfter(deadline: .now() + t) { [weak self] in
                    guard let self, self.wanted, !self.isFirstResponder else { return }
                    self.becomeFirstResponder()
                }
            }
        }
    }
    override var canBecomeFirstResponder: Bool { true }
    var hasText: Bool { true }
    var autocapitalizationType: UITextAutocapitalizationType = .none
    var autocorrectionType: UITextAutocorrectionType = .no
    var spellCheckingType: UITextSpellCheckingType = .no
    var returnKeyType: UIReturnKeyType = .search
    func insertText(_ text: String) { for ch in text { send(String(ch)) } }
    func deleteBackward() { send("Backspace") }
    private func send(_ k: String) {
        guard let d = try? JSONSerialization.data(withJSONObject: [k]), let j = String(data: d, encoding: .utf8) else { return }
        web?.evaluateJavaScript("window.pungWindow && window.pungWindow.typed(\(j)[0])")
    }
}

/// an instrument's picture, as Pung draws it on this iPad (src/screendraw.go, served at /screens/<id>/): its panel, or
/// its first page. Read once, no larger than it is ever shown, and kept while there is room (a plugin's process has little).
@MainActor
final class RackPictures {
    static let shared = RackPictures()
    /// how a picture stands on the page: dark; on a light page as its maker drew the panel ("<name>-original.png"); there
    /// with the faceplates light too ("<name>-light.png": scripts/draw-shots.py)
    enum Light: String { case dark = "", page = " page", all = " all" }
    private var index: [String: Any]?
    private let images = { let c = NSCache<NSString, UIImage>(); c.totalCostLimit = 48 << 20; return c }()
    /// who waits for which picture. Everyone who asks is told: a row made anew while its picture was still being read (a search typed
    /// and cleared) stayed dark for good, for only the first one that asked heard of it (the owner in AUM, 2026-12-29)
    private var waiting: [String: [(UIImage) -> Void]] = [:]
    /// pictures are read one after another on a thread of their own: Pung's answer is waited for there, and the pool of Swift's
    /// tasks, which a busy host leaves little of, is not
    /// (a test: an index that names nothing at first, as Pung's while it starts)
    nonisolated private static let testedLate = ProcessInfo.processInfo.arguments.contains("-pung-uitest-late-pictures")
    private let reader = DispatchQueue(label: "live.pung.pictures", qos: .userInitiated)

    private func key(_ module: String, _ light: Light) -> String { module + light.rawValue }
    func image(_ module: String, _ light: Light) -> UIImage? { images.object(forKey: key(module, light) as NSString) }

    func want(_ module: String, _ light: Light, then: @escaping (UIImage) -> Void) {
        let key = key(module, light)
        if let i = images.object(forKey: key as NSString) { then(i); return }
        if waiting[key] != nil { waiting[key]?.append(then); return }
        waiting[key] = [then]
        read(module, light, key, again: 0)
    }

    /// reads a picture; one that could not be had (Pung still starting, or busy) is asked for again, a little later each time
    private func read(_ module: String, _ light: Light, _ key: String, again: Int) {
        let known = index
        reader.async {
            var idx = known
            if idx == nil {
                let (code, data) = PungScheme.call("GET", "/screens/index.json")
                if code == 200 { idx = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] }
            }
            if Self.testedLate && again < 2 { idx = [:] }
            let e = idx?[module] as? [String: Any]
            let file = (e?["panel"] as? String) ?? ((e?["pages"] as? [[String: Any]])?.first?["file"] as? String)
            var img: UIImage?
            if let file {
                let path = light == .dark ? file : file.replacingOccurrences(of: ".png", with: light == .all ? "-light.png" : "-original.png")
                let (code, data) = PungScheme.call("GET", "/screens/\(module)/\(path)")
                if code == 200, let whole = UIImage(data: data) {
                    // (made ready beforehand where that can be had; where not, short of memory in a plugin, the picture as it is)
                    img = (whole.size.width > 1440 ? whole.preparingThumbnail(of: CGSize(width: 1440, height: 240)) : whole.preparingForDisplay()) ?? whole
                }
                if img == nil { PageLog.log.error("pictures: \(module, privacy: .public)/\(path, privacy: .public): \(code), \(data.count) bytes, try \(again)") }
            } else {
                PageLog.log.error("pictures: no picture named for \(module, privacy: .public) in an index of \(idx?.count ?? -1), try \(again)")
            }
            DispatchQueue.main.async { MainActor.assumeIsolated {
                if file != nil { self.index = idx }   // (kept only once it named one: asked for while Pung starts it is empty, and that was kept for good)
                if let img {
                    self.images.setObject(img, forKey: key as NSString, cost: Int(img.size.width * img.size.height * 4))
                    self.waiting.removeValue(forKey: key)?.forEach { $0(img) }   // (handed over: the store may have let it go again already, where room is short)
                } else if again < 20 {
                    // (an instrument Pung draws the picture of itself is in the index only then: it is read anew)
                    if file == nil { self.index = nil }
                    DispatchQueue.main.asyncAfter(deadline: .now() + min(20, 0.4 * Double(1 << min(again, 10)))) { MainActor.assumeIsolated { self.read(module, light, key, again: again + 1) } }
                } else {
                    self.waiting.removeValue(forKey: key)   // (given up for now: the next row that shows it asks afresh)
                }
            } }
        }
    }
}

/// an instrument's picture in a list or a card (a dark ground until it is there)
struct RackPicture: View {
    let module: String
    @Environment(\.colorScheme) private var scheme
    @ObservedObject private var look = PungLook.shared
    @State private var image: UIImage?
    private var light: RackPictures.Light { scheme != .light ? .dark : look.faceplates == .light ? .all : .page }
    private func show() {
        let light = light
        if let i = RackPictures.shared.image(module, light) { image = i }
        else { RackPictures.shared.want(module, light) { i in if light == self.light { image = i } } }
    }
    var body: some View {
        ZStack {
            light == .dark ? RackLook.screen : RackLook.raise
            if let image { Image(uiImage: image).resizable().interpolation(.high) }
        }
        .aspectRatio(6, contentMode: .fit)
        .clipShape(RoundedRectangle(cornerRadius: 5))
        .accessibilityHidden(true)
        .onAppear { show() }
        .onChange(of: light) { _, _ in show() }
    }
}
