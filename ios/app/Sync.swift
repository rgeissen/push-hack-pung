// Pung Sync on an iPad (docs/PUNG-IOS.md, 5a): joining the player's account with one sign-in, saying before iOS asks
// for the local network why it will, and keeping how it stands where the player looks (the Rack's toolbar, the
// plugin's foot, pung.live's Deployments). The synchronizing itself is Pung's own peer tier, the same on every Pung.
import AuthenticationServices
import BackgroundTasks
import Foundation
import SwiftUI
import UIKit

// ---- joining ------------------------------------------------------------------------------------------------------

/// pung.live, or a staging copy of it for a test (PUNG_SITE_ORIGIN, as Pung itself reads it)
enum PungSite {
    static var origin: String {
        let s = ProcessInfo.processInfo.environment["PUNG_SITE_ORIGIN"] ?? ""
        return s.isEmpty ? "https://pung.live" : s
    }
    static let callbackScheme = "live.pung.ios"
}

@MainActor
final class SyncJoin: NSObject, ObservableObject, ASWebAuthenticationPresentationContextProviding {
    static let shared = SyncJoin()

    enum Step: Equatable { case idle, signingIn, explaining, joining, joined(String), failed(String) }
    @Published var step = Step.idle
    private var session: ASWebAuthenticationSession?
    private var handed: [String: Any]?

    /// one tap: pung.live's own sign-in, in iOS's sheet (sharing Safari's: a player signed in there is through with
    /// iOS's Continue alone). The page adds this iPad to the account and hands back the grant (connect.html).
    func start() {
        PageLog.log.error("pung sync: sign-in asked (\(String(describing: self.step), privacy: .public))")
        if case .signingIn = step { return }
        Task {
            // who this iPad is, for the account (its certificate's fingerprint): Pung answers in the process
            let (code, body) = await Task.detached { PungScheme.call("GET", "/api/peers/identity") }.value
            guard code == 200, let me = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any],
                  let fp = me["id"] as? String else {
                PageLog.log.error("pung sync: no identity from Pung (\(code, privacy: .public)): \(String(decoding: body.prefix(200), as: UTF8.self), privacy: .public)")
                step = .failed("Pung is still starting. Try again in a moment.")
                return
            }
            var q = URLComponents(string: PungSite.origin + "/connect.html")!
            q.queryItems = [URLQueryItem(name: "app", value: "ipad"), URLQueryItem(name: "id", value: fp),
                            URLQueryItem(name: "name", value: UIDevice.current.model),
                            URLQueryItem(name: "back", value: PungSite.callbackScheme)]
            let s = ASWebAuthenticationSession(url: q.url!, callbackURLScheme: PungSite.callbackScheme) { [weak self] url, err in
                Task { @MainActor in self?.signedIn(url, err) }
            }
            s.presentationContextProvider = self
            s.prefersEphemeralWebBrowserSession = false
            session = s
            step = .signingIn
            let started = s.start()
            PageLog.log.error("pung sync: the sign-in sheet \(started ? "opened" : "did not open", privacy: .public) for \(PungSite.origin, privacy: .public)")
            if !started { step = .failed("The sign-in could not be opened.") }
        }
    }

    func presentationAnchor(for session: ASWebAuthenticationSession) -> ASPresentationAnchor {
        UIApplication.shared.connectedScenes.compactMap { ($0 as? UIWindowScene)?.keyWindow }.first ?? ASPresentationAnchor()
    }

    // the sheet came back: live.pung.ios://joined#<base64url of {grant, deployments, name}>
    private func signedIn(_ url: URL?, _ err: Error?) {
        session = nil
        // (how a sign-in ended, in the app's log: a player's "it did nothing" is answered from it)
        PageLog.log.error("pung sync: sign-in ended: \(url == nil ? "no address" : "an address", privacy: .public) \(err.map { String(describing: $0) } ?? "no error", privacy: .public)")
        if let e = err as? ASWebAuthenticationSessionError, e.code == .canceledLogin { step = .idle; return }
        guard let url, let frag = url.fragment, let raw = Data(base64URL: frag),
              let doc = (try? JSONSerialization.jsonObject(with: raw)) as? [String: Any], doc["grant"] != nil else {
            step = .failed(err.map { "The sign-in did not finish: \($0.localizedDescription)" } ?? "pung.live gave nothing back. Try again.")
            return
        }
        handed = doc
        step = .explaining   // (what iOS will ask, said first: SyncExplain)
    }

    /// after the player read what iOS will ask: this iPad joins (its Pung registers itself with the grant)
    func join() {
        guard let doc = handed else { step = .idle; return }
        step = .joining
        Task {
            let body = (try? JSONSerialization.data(withJSONObject: ["grant": doc["grant"] as Any, "deployments": doc["deployments"] as Any,
                                                                      "name": doc["name"] as Any])) ?? Data()
            let (code, reply) = await Task.detached { PungScheme.call("POST", "/api/peers/register", body) }.value
            let r = ((try? JSONSerialization.jsonObject(with: reply)) as? [String: Any]) ?? [:]
            // (in the account, with other Pungs or alone: an account's first Pung has nobody to be in step with yet)
            if code == 200, r["in_account"] as? Bool == true || r["registered"] as? Bool == true {
                handed = nil
                step = .joined((doc["name"] as? String) ?? "your account")
                PageHost.shared.reload()
                SyncMonitor.shared.look()
            } else {
                step = .failed((r["error"] as? String) ?? "This iPad could not join (\(code)).")
            }
        }
    }

    func cancel() { handed = nil; step = .idle }
}

/// before iOS asks for the local network: what it is for, in one sentence, and nothing else to decide
struct SyncExplain: View {
    @ObservedObject var join = SyncJoin.shared
    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Label("Signed in", systemImage: "checkmark.circle.fill").font(.headline).foregroundStyle(.green)
            Text("One more thing").font(.largeTitle.weight(.bold))
            Text("This iPad now keeps your presets, stacks, racks and instrument files in step with your other Pungs on this Wi-Fi. iOS will ask once to use the local network: say Allow.")
                .font(.body)
            Spacer()
            Button { join.join() } label: { Text("Continue").frame(maxWidth: .infinity, minHeight: 44) }
                .buttonStyle(.borderedProminent).tint(RackLook.sound)
        }
        .padding(28)
        .frame(maxWidth: 520)
        .interactiveDismissDisabled()
    }
}

extension Data {
    init?(base64URL s: String) {
        var b = s.replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        while b.count % 4 != 0 { b += "=" }
        self.init(base64Encoded: b)
    }
}

// ---- how it stands ------------------------------------------------------------------------------------------------

/// the peer tier's state, read from Pung every few seconds while the app is in front, and written where the plugin
/// reads it (the App Group: <group>/Pung/sync.json), so the Rack inside a host can say how it stands too
@MainActor
final class SyncMonitor: ObservableObject {
    static let shared = SyncMonitor()
    struct Peer: Equatable { let name: String; let state: String }
    @Published private(set) var registered = false
    @Published private(set) var on = false
    @Published private(set) var peers = [Peer]()
    @Published private(set) var doing: String?
    @Published private(set) var last: Date?
    private var timer: Timer?

    /// one word for the toolbar's mark
    var summary: String {
        if !registered { return "Not in step" }
        if !on { return "Switched off" }
        if doing != nil { return "Bringing in" }
        if peers.isEmpty { return "In your account" }   // (its first Pung: the others join when they sign in)
        let inStep = peers.filter { $0.state == "in step" || $0.state == "calls" }.count
        return inStep == peers.count ? "In step" : inStep > 0 ? "\(inStep) of \(peers.count) in step" : "Reaching"
    }
    var symbol: String {
        if !registered || !on { return "icloud.slash" }
        if doing != nil { return "arrow.triangle.2.circlepath" }
        let inStep = peers.filter { $0.state == "in step" || $0.state == "calls" }.count
        return peers.isEmpty || inStep == peers.count ? "checkmark.icloud" : "exclamationmark.icloud"
    }

    func start() {
        guard timer == nil else { return }
        Task.detached { _ = PungScheme.call("POST", "/api/peers/look") }   // (back in front: the others are called now)
        look()
        timer = Timer.scheduledTimer(withTimeInterval: 5, repeats: true) { _ in Task { @MainActor in SyncMonitor.shared.look() } }
    }
    func stop() { timer?.invalidate(); timer = nil; UIApplication.shared.isIdleTimerDisabled = false }

    func look() {
        Task {
            let (code, body) = await Task.detached { PungScheme.call("GET", "/api/peers") }.value
            guard code == 200, let st = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any] else { return }
            registered = st["in_account"] as? Bool ?? st["registered"] as? Bool ?? false   // (in the account, alone or not)
            on = st["on"] as? Bool ?? false
            peers = ((st["peers"] as? [[String: Any]]) ?? []).map { Peer(name: $0["name"] as? String ?? "?", state: $0["state"] as? String ?? "") }
            doing = (st["doing"] as? [String: Any])?["name"] as? String
            if let rec = (st["recent"] as? [[String: Any]])?.first, let at = rec["at"] as? String {
                last = ISO8601DateFormatter.flexible.date(from: at)
            }
            // while files arrive or go the screen does not go dark by itself: iPadOS stops an app as it is locked
            if timer != nil { UIApplication.shared.isIdleTimerDisabled = registered && on && (doing != nil || peers.contains { $0.state == "syncing" }) }
            write()
        }
    }

    // for the plugin's foot (RackScreen reads it: SyncLine)
    private func write() {
        let doc: [String: Any] = ["registered": registered, "on": on, "summary": summary,
                                  "peers": peers.map { ["name": $0.name, "state": $0.state] },
                                  "at": ISO8601DateFormatter().string(from: Date())]
        if let d = try? JSONSerialization.data(withJSONObject: doc) {
            try? d.write(to: PungEngine.group.appendingPathComponent("Pung/sync.json"), options: .atomic)
        }
    }
}

extension ISO8601DateFormatter {
    /// RFC 3339 with or without fractions of a second (Go writes them when there are any)
    static let flexible: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()
}

// ---- in the background --------------------------------------------------------------------------------------------

/// iOS's background refresh: a round with the player's other Pungs when iOS grants the app a moment
enum SyncInBackground {
    static let task = "live.pung.sync"

    static func register() {
        BGTaskScheduler.shared.register(forTaskWithIdentifier: task, using: nil) { t in
            guard let t = t as? BGAppRefreshTask else { return }
            schedule()   // (the next one, whatever happens to this)
            let work = Task {
                // Pung is up in this process (the app was started for this): its peers loop runs by itself; this
                // waits while it brings anything in, up to most of the time iOS gives
                let end = Date().addingTimeInterval(25)
                while Date() < end {
                    let (code, body) = await Task.detached { PungScheme.call("GET", "/api/peers") }.value
                    if code == 200, let st = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any],
                       st["doing"] == nil, (st["peers"] as? [[String: Any]])?.contains(where: { ($0["state"] as? String) == "in step" }) == true {
                        break
                    }
                    try? await Task.sleep(for: .seconds(1))
                }
                t.setTaskCompleted(success: true)
            }
            t.expirationHandler = { work.cancel(); t.setTaskCompleted(success: false) }
        }
    }

    static func schedule() {
        let r = BGAppRefreshTaskRequest(identifier: task)
        r.earliestBeginDate = Date(timeIntervalSinceNow: 20 * 60)
        try? BGTaskScheduler.shared.submit(r)
    }
}
