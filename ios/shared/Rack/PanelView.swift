// An instrument's own panel in the Rack: Pung's one drawing of it (src/web/window.js replaying Pung's view; CLAUDE.md:
// "never decide anything about an instrument in the window's script"), the same on a Push, a Mac and here. Its sounds
// are in it too (window.html?sounds=1: the one sound browser), and so are its pages and Pung's modulation (ASSIGN).
// Touch drives it as a pointer does. The window is six to one; the view keeps that.
import SwiftUI
import UIKit
import WebKit

struct PanelView: View {
    let device: Int
    var sounds = false
    let name: String
    @State private var drawn = false

    var body: some View {
        ZStack {
            PanelWeb(device: device, sounds: sounds, drawn: $drawn)
            if !drawn {   // (Pung makes the device and draws its first frame: a moment, said)
                // (in place of iOS's spinner, where the panel will be: the mark's dot rides while Pung wakes it)
                Label { Text("Waking \(name)…") } icon: { PungWait(size: 20) }
                    .font(.subheadline).foregroundStyle(.white.opacity(0.75)).environment(\.colorScheme, .dark)
            }
        }
        .onChange(of: device) { _, _ in drawn = false }
    }
}

private struct PanelWeb: UIViewRepresentable {
    /// the device's number in Pung (RackDevice.n)
    let device: Int
    /// open with its sound list showing
    var sounds = false
    @Binding var drawn: Bool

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
        w.scrollView.isScrollEnabled = false
        w.scrollView.bounces = false
        w.layer.cornerRadius = 10
        w.layer.masksToBounds = true
        w.accessibilityLabel = "The instrument's panel"
        w.addGestureRecognizer(context.coordinator.holder)
        load(w, context.coordinator)
        return w
    }

    func updateUIView(_ w: WKWebView, context: Context) {
        DispatchQueue.main.async { context.coordinator.holdScrolling(around: w) }
        if context.coordinator.shown != key { load(w, context.coordinator); return }
        // Panel | Sounds: told to the window, which shows the list or the panel whatever it shows now (src/winview.go,
        // "sounds"). Loading the page again with ?sounds=1 pressed Enter, which turns the list the other way: build 5
        // stayed in the list for Panel and closed it for Sounds (2026-12-20)
        if context.coordinator.sounds != sounds {
            context.coordinator.sounds = sounds
            w.evaluateJavaScript("window.pungWindow && window.pungWindow.sounds(\(sounds))")
        }
    }

    func makeCoordinator() -> Shown { Shown(drawn: $drawn) }
    final class Shown: NSObject, WKScriptMessageHandler, UIGestureRecognizerDelegate {
        var shown = ""
        var sounds = false
        let drawn: Binding<Bool>
        /// a drag that starts on the panel is the instrument's: the scroll views around it wait for this one, which
        /// begins with every drag on the panel and takes nothing from the page (it only holds them). Without it, turning
        /// a control scrolled the chain's view with it (the owner on his iPad, build 5, 2026-12-20)
        let holder = UIPanGestureRecognizer()
        private var held = Set<ObjectIdentifier>()
        init(drawn: Binding<Bool>) {
            self.drawn = drawn
            super.init()
            holder.cancelsTouchesInView = false
            holder.delaysTouchesBegan = false
            holder.delaysTouchesEnded = false
            holder.delegate = self
        }
        func holdScrolling(around w: UIView) {
            var v = w.superview
            while let s = v {
                if let sv = s as? UIScrollView, !held.contains(ObjectIdentifier(sv)) {
                    held.insert(ObjectIdentifier(sv))
                    sv.panGestureRecognizer.require(toFail: holder)
                }
                v = s.superview
            }
        }
        // (the page's own touches go on as they are)
        func gestureRecognizer(_ g: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith o: UIGestureRecognizer) -> Bool { true }
        func userContentController(_ c: WKUserContentController, didReceive m: WKScriptMessage) {
            DispatchQueue.main.async { self.drawn.wrappedValue = true }
        }
    }

    static func dismantleUIView(_ w: WKWebView, coordinator: Shown) {
        w.configuration.userContentController.removeScriptMessageHandler(forName: "drawn")   // (it holds the coordinator)
    }

    private var key: String { "\(device)" }   // (a new device is a new page; its sounds are a switch in it)

    private func load(_ w: WKWebView, _ c: Shown) {
        c.shown = key
        c.sounds = sounds
        DispatchQueue.main.async { c.drawn.wrappedValue = false }
        w.load(URLRequest(url: URL(string: "pung://pung/window.html?n=\(device)\(sounds ? "&sounds=1" : "")")!))
    }
}

/// an instrument's picture, as Pung draws it on this iPad (src/screendraw.go, served at /screens/<id>/): its panel, or
/// its first page. Read once and kept for the life of the process.
@MainActor
final class RackPictures {
    static let shared = RackPictures()
    private var index: [String: Any]?
    private var images = [String: UIImage]()
    private var asking = Set<String>()

    func image(_ module: String) -> UIImage? { images[module] }

    func want(_ module: String, then: @escaping () -> Void) {
        if images[module] != nil || asking.contains(module) { return }
        asking.insert(module)
        Task.detached(priority: .utility) {
            let idx = await self.readIndex()
            guard let e = idx?[module] as? [String: Any] else { return }
            let file = (e["panel"] as? String) ?? ((e["pages"] as? [[String: Any]])?.first?["file"] as? String)
            guard let file else { return }
            let (code, data) = PungScheme.call("GET", "/screens/\(module)/\(file)")
            guard code == 200, let img = UIImage(data: data) else { return }
            await MainActor.run { self.images[module] = img; then() }
        }
    }

    private func readIndex() async -> [String: Any]? {
        if let index { return index }
        let (code, data) = await Task.detached { PungScheme.call("GET", "/screens/index.json") }.value
        guard code == 200, let j = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] else { return nil }
        index = j
        return j
    }
}

/// an instrument's picture in a list or a card (a dark ground until it is there)
struct RackPicture: View {
    let module: String
    @State private var image: UIImage?
    var body: some View {
        ZStack {
            RackLook.screen
            if let image { Image(uiImage: image).resizable().interpolation(.high) }
        }
        .aspectRatio(6, contentMode: .fit)
        .clipShape(RoundedRectangle(cornerRadius: 5))
        .accessibilityHidden(true)
        .onAppear {
            image = RackPictures.shared.image(module)
            RackPictures.shared.want(module) { image = RackPictures.shared.image(module) }
        }
    }
}
