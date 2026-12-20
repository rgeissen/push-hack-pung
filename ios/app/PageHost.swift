// The iPad's own deployment site (docs/PUNG-IOS.md, 5a): Pung's own page, the same page every Pung has (src/web), in
// the app. One web view for the whole app, moved into whichever of its sections is shown, so the page keeps its state
// between them (a sound being browsed, a list scrolled) as it does in a browser. The page knows it is in the app by the
// message handler given to it (app.js, APP): it then has no bar of its own (the app's tabs are it), and its sign-in is
// the app's (SyncJoin). Its dialogs are shown natively (a web view answers confirm() "no" by itself otherwise), and a
// link out of Pung opens in Safari.
import SwiftUI
import UIKit
import WebKit

/// a section of Pung's own page, as the app's tabs name them (src/web/modules.js, route)
enum PageSection: String, CaseIterable, Identifiable {
    case live, instruments, presets, stacks, setup
    var id: String { rawValue }
    var title: String {
        switch self {
        case .live: "Live"
        case .instruments: "Instruments"
        case .presets: "Presets"
        case .stacks: "Stacks"
        case .setup: "Setup"
        }
    }
    var symbol: String {
        switch self {
        case .live: "waveform"
        case .instruments: "pianokeys"
        case .presets: "music.note.list"
        case .stacks: "square.3.layers.3d"
        case .setup: "gearshape"
        }
    }
    var hash: String {
        switch self {
        case .live: "#live"
        case .instruments: "#modules"
        case .presets: "#library"
        case .stacks: "#stacks"
        case .setup: "#setup"
        }
    }
}

@MainActor
final class PageHost: NSObject, WKScriptMessageHandler, WKUIDelegate, WKNavigationDelegate {
    static let shared = PageHost()
    let web: WKWebView
    private var loaded = false
    private var section = PageSection.live
    /// what the page asks of the app ({do: "join"}, {do: "peers", ...})
    var onMessage: (([String: Any]) -> Void)?

    override init() {
        web = PungScheme.webView(frame: .zero)
        super.init()
        web.configuration.userContentController.add(self, name: "pungApp")
        web.uiDelegate = self
        web.navigationDelegate = self
        web.allowsBackForwardNavigationGestures = false
    }

    /// the page at a section: loaded once, then moved between sections by its own routing (no reload)
    func show(_ s: PageSection) {
        section = s
        if !loaded {
            loaded = true
            web.load(URLRequest(url: URL(string: "pung://pung/" + s.hash)!))
        } else {
            web.evaluateJavaScript("if (location.hash !== '\(s.hash)') location.hash = '\(s.hash)';", completionHandler: nil)
        }
    }

    /// the page read anew (after the app joined an account: Setup shows the deployments)
    func reload() { web.reload() }

    func userContentController(_ c: WKUserContentController, didReceive m: WKScriptMessage) {
        if let body = m.body as? [String: Any] { onMessage?(body) }
    }

    // ---- the page's own dialogs, natively ----------------------------------------------------------------------

    private var presenter: UIViewController? {
        var top = web.window?.rootViewController
        while let p = top?.presentedViewController { top = p }
        return top
    }

    func webView(_ w: WKWebView, runJavaScriptAlertPanelWithMessage message: String, initiatedByFrame f: WKFrameInfo,
                 completionHandler done: @escaping () -> Void) {
        let a = UIAlertController(title: nil, message: message, preferredStyle: .alert)
        a.addAction(UIAlertAction(title: "OK", style: .default) { _ in done() })
        guard let p = presenter else { done(); return }
        p.present(a, animated: true)
    }

    func webView(_ w: WKWebView, runJavaScriptConfirmPanelWithMessage message: String, initiatedByFrame f: WKFrameInfo,
                 completionHandler done: @escaping (Bool) -> Void) {
        let a = UIAlertController(title: nil, message: message, preferredStyle: .alert)
        a.addAction(UIAlertAction(title: "Cancel", style: .cancel) { _ in done(false) })
        a.addAction(UIAlertAction(title: "OK", style: .default) { _ in done(true) })
        guard let p = presenter else { done(false); return }
        p.present(a, animated: true)
    }

    func webView(_ w: WKWebView, runJavaScriptTextInputPanelWithPrompt prompt: String, defaultText: String?,
                 initiatedByFrame f: WKFrameInfo, completionHandler done: @escaping (String?) -> Void) {
        let a = UIAlertController(title: nil, message: prompt, preferredStyle: .alert)
        a.addTextField { $0.text = defaultText }
        a.addAction(UIAlertAction(title: "Cancel", style: .cancel) { _ in done(nil) })
        a.addAction(UIAlertAction(title: "OK", style: .default) { _ in done(a.textFields?.first?.text) })
        guard let p = presenter else { done(nil); return }
        p.present(a, animated: true)
    }

    // a link out of Pung (pung.live, a maker's repository) opens in Safari; the page itself stays
    func webView(_ w: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping @MainActor @Sendable (WKNavigationActionPolicy) -> Void) {
        if let url = action.request.url, url.scheme == "http" || url.scheme == "https" {
            UIApplication.shared.open(url)
            decisionHandler(.cancel)
            return
        }
        decisionHandler(.allow)
    }

    // window.open (a device's window, a link with target=_blank): out to Safari when it leaves Pung, else here
    func webView(_ w: WKWebView, createWebViewWith c: WKWebViewConfiguration, for action: WKNavigationAction,
                 windowFeatures: WKWindowFeatures) -> WKWebView? {
        if let url = action.request.url {
            if url.scheme == "http" || url.scheme == "https" { UIApplication.shared.open(url) } else { w.load(URLRequest(url: url)) }
        }
        return nil
    }
}

/// a section of the page in the app's window: the one web view is put here whenever this section comes on screen
struct PageTab: UIViewRepresentable {
    let section: PageSection
    func makeUIView(context: Context) -> PageSlot { PageSlot(section: section) }
    func updateUIView(_ v: PageSlot, context: Context) { v.section = section; v.claim() }
}

final class PageSlot: UIView {
    var section: PageSection
    init(section: PageSection) {
        self.section = section
        super.init(frame: .zero)
        backgroundColor = .systemBackground
    }
    required init?(coder: NSCoder) { fatalError("not from a storyboard") }

    // (a tab shown again is put back in the window: the page comes with it)
    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window != nil { claim() }
    }

    func claim() {
        guard window != nil else { return }
        MainActor.assumeIsolated {
            let web = PageHost.shared.web
            if web.superview !== self {
                web.removeFromSuperview()
                web.frame = bounds
                web.autoresizingMask = [.flexibleWidth, .flexibleHeight]
                addSubview(web)
            }
            PageHost.shared.show(section)
        }
    }
}
