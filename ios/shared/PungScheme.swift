// pung:// — Pung's page for this process's own web views, served by Pung itself with no port (src/inproc.go;
// docs/PUNG-IOS.md, "The design", 2). A port on an iPad is one any other app may hold first or knock on; a scheme
// handler is reached by this process's web views alone. Each request goes to Pung's handlers through PungServeStart,
// and the answer is handed to the web view part by part as Pung writes it, so the live pictures and a window's frames
// (Server-Sent Events) stream as they do over a socket.
import Foundation
import os
import WebKit

/// what a page of Pung's says went wrong, into the process's log
final class PageLog: NSObject, WKScriptMessageHandler {
    static let shared = PageLog()
    static let log = Logger(subsystem: "live.pung", category: "page")
    func userContentController(_ c: WKUserContentController, didReceive m: WKScriptMessage) {
        PageLog.log.error("pung page: \(String(describing: m.body), privacy: .public)")
    }
}

final class PungScheme: NSObject, WKURLSchemeHandler {
    static let shared = PungScheme()
    /// the Rack's page: the process's own rack (the app's), or a plugin instance's (racks.go)
    static let rack = URL(string: "pung://pung/#rack")!
    static func rack(_ instance: Int32) -> URL { URL(string: "pung://pung/?rack=\(instance)#rack")! }

    /// a web view that reaches Pung through pung://
    static func webView(frame: CGRect) -> WKWebView {
        let c = WKWebViewConfiguration()
        c.setURLSchemeHandler(shared, forURLScheme: "pung")
        // a page's script errors go to this process's log (Console.app, `log stream`): a page that draws nothing says why
        let tell = WKUserScript(source: """
            addEventListener('error', e => webkit.messageHandlers.pung.postMessage('error: ' + e.message + ' at ' + e.filename + ':' + e.lineno));
            addEventListener('unhandledrejection', e => webkit.messageHandlers.pung.postMessage('rejected: ' + (e.reason && e.reason.message || e.reason)));
            """, injectionTime: .atDocumentStart, forMainFrameOnly: false)
        c.userContentController.addUserScript(tell)
        c.userContentController.add(PageLog.shared, name: "pung")
        let w = WKWebView(frame: frame, configuration: c)
        #if DEBUG
        w.isInspectable = true
        #endif
        w.isOpaque = false
        w.backgroundColor = UIColor(red: 0.055, green: 0.055, blue: 0.06, alpha: 1)
        return w
    }

    /// one request: its number in Pung once it has one, and whether the web view stopped it (read on the main queue)
    private final class Req {
        var id: Int32 = 0
        var stopped = false
    }
    private var reqs = [ObjectIdentifier: Req]()
    private let lock = NSLock()
    private let work = DispatchQueue(label: "live.pung.scheme", qos: .userInitiated, attributes: .concurrent)

    func webView(_ webView: WKWebView, start task: WKURLSchemeTask) {
        guard let url = task.request.url, let parts = URLComponents(url: url, resolvingAgainstBaseURL: false) else {
            task.didFailWithError(URLError(.badURL))
            return
        }
        var target = parts.percentEncodedPath.isEmpty ? "/" : parts.percentEncodedPath
        if let q = parts.percentEncodedQuery { target += "?" + q }
        let method = task.request.httpMethod ?? "GET"
        let body = task.request.httpBody ?? task.request.httpBodyStream.map(Self.drain) ?? Data()
        let r = Req()
        let key = ObjectIdentifier(task)
        lock.lock(); reqs[key] = r; lock.unlock()
        work.async { [self] in
            // Pung answers a moment after the process starts (its handlers are there once it has laid itself out)
            var id: Int32 = 0
            for _ in 0..<2400 {
                id = body.withUnsafeBytes { b in PungServeStart(method, target, b.baseAddress, Int32(b.count)) }
                if id != 0 || isStopped(r) { break }
                usleep(50_000)
            }
            lock.lock(); r.id = id; let gone = r.stopped; lock.unlock()
            if gone || id == 0 {
                if id != 0 { PungServeEnd(id) }
                DispatchQueue.main.async { if !r.stopped { r.stopped = true; task.didFailWithError(URLError(.cannotConnectToHost)) } }
                return
            }
            var ctype: UnsafeMutablePointer<CChar>?
            let code = PungServeHead(id, &ctype)
            PageLog.log.debug("pung scheme: \(method, privacy: .public) \(target, privacy: .public) -> \(code)")
            let type = ctype.map { String(cString: $0) } ?? ""
            free(ctype)
            let resp = HTTPURLResponse(url: url, statusCode: Int(code), httpVersion: "HTTP/1.1",
                                       headerFields: ["Content-Type": type, "Cache-Control": "no-store"])!
            DispatchQueue.main.async { if !r.stopped { task.didReceive(resp) } }
            var buf = [UInt8](repeating: 0, count: 1 << 16)
            while true {
                let n = buf.withUnsafeMutableBytes { PungServeRead(id, $0.baseAddress, Int32($0.count)) }
                if n <= 0 { break }
                let d = Data(buf[0..<Int(n)])
                DispatchQueue.main.async { if !r.stopped { task.didReceive(d) } }
            }
            PungServeEnd(id)
            DispatchQueue.main.async {
                if !r.stopped { r.stopped = true; task.didFinish() }
                self.lock.lock(); self.reqs[key] = nil; self.lock.unlock()
            }
        }
    }

    // the page stopped it (it went, or closed an event stream): Pung's handler is told, and the task is never touched again
    func webView(_ webView: WKWebView, stop task: WKURLSchemeTask) {
        let key = ObjectIdentifier(task)
        lock.lock()
        let r = reqs.removeValue(forKey: key)
        r?.stopped = true
        let id = r?.id ?? 0
        lock.unlock()
        if id != 0 { PungServeEnd(id) }
    }

    private func isStopped(_ r: Req) -> Bool {
        lock.lock(); defer { lock.unlock() }
        return r.stopped
    }

    private static func drain(_ s: InputStream) -> Data {
        var d = Data()
        var buf = [UInt8](repeating: 0, count: 1 << 14)
        s.open()
        defer { s.close() }
        while s.hasBytesAvailable {
            let n = s.read(&buf, maxLength: buf.count)
            if n <= 0 { break }
            d.append(buf, count: n)
        }
        return d
    }

    /// one request to Pung in this process, answered whole: its status (0 while Pung is not up) and its body. Blocks
    /// while Pung answers: never on the main queue for a call that may take a while.
    static func call(_ method: String, _ path: String, _ body: Data? = nil) -> (Int, Data) {
        let b = body ?? Data()
        let id = b.withUnsafeBytes { PungServeStart(method, path, $0.baseAddress, Int32($0.count)) }
        if id == 0 { return (0, Data()) }
        var ctype: UnsafeMutablePointer<CChar>?
        let code = PungServeHead(id, &ctype)
        free(ctype)
        var out = Data()
        var buf = [UInt8](repeating: 0, count: 1 << 16)
        while true {
            let n = buf.withUnsafeMutableBytes { PungServeRead(id, $0.baseAddress, Int32($0.count)) }
            if n <= 0 { break }
            out.append(buf, count: Int(n))
        }
        PungServeEnd(id)
        return (Int(code), out)
    }
}
