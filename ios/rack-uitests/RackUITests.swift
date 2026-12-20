// The Pung Rack's native face driven as a player drives it (docs/PUNG-IOS.md): the app launched in the iPad simulator,
// a chain added with an instrument through the add sheet, its panel drawn, the chain duplicated, the Rack's overview
// with mute, solo and the way in, Keys with a zone set by playing, a screenshot at each step (kept in the result), and Apple's accessibility audit over each screen.
//
//   xcodebuild test -project ios/Pung.xcodeproj -scheme RackUITests -destination 'platform=iOS Simulator,name=Pung iPad'
import XCTest
import UIKit

final class RackUITests: XCTestCase {
    let app = XCUIApplication()

    override func setUp() {
        continueAfterFailure = true   // (an audit's findings are all said; a step that cannot go on stops by its own guard)
        app.launchArguments = ["-pung-uitest"]   // (a rack of its own, fresh: the app's own is left alone)
        if name.contains("Drag") {
            // the largest text: the chain's view is then taller than the screen, so a drag it took would leave it scrolled
            app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        }
        XCUIDevice.shared.orientation = .portrait   // (whatever an earlier run left: a turned simulator draws half a window)
        app.launch()
    }

    private func shot(_ name: String) {
        let a = XCTAttachment(screenshot: app.screenshot())
        a.name = name
        a.lifetime = .keepAlways
        add(a)
    }

    /// the audit: every issue on the screen said, then none may stand
    private func audit(_ screen: String) throws {
        var found = [String]()
        try app.performAccessibilityAudit { issue in
            let what = "\(issue.compactDescription): \(issue.element?.label ?? "?") (\(issue.element?.elementType.rawValue ?? 0)) at \(issue.element?.frame ?? .zero) id \(issue.element?.identifier ?? "")"
            // an instrument's own screen (a picture of it, its live panel) is a hardware screen drawn as it is, words
            // and all; what it is, is said by the label beside it. Said here, and not counted.
            let type = issue.element?.elementType
            if (issue.element == nil || type == .image || type == .webView || type == .other) && (issue.element?.label ?? "").isEmpty
                && (issue.auditType == .contrast || issue.auditType == .elementDetection) {
                print("audit \(screen) (an instrument's own screen, not counted): \(what)")
                return true
            }
            // iOS's own tab bar does not grow with the text size (it shows the Large Content Viewer when held instead):
            // the audit names no element for it, one finding per tab. Said here, and not counted.
            if issue.element == nil && issue.auditType == .dynamicType && issue.compactDescription.contains("partially") {
                print("audit \(screen) (iOS's tab bar, not counted): \(what)")
                return true
            }
            found.append(what)
            return true
        }
        for f in found { print("audit \(screen): \(f)") }
        XCTAssertTrue(found.isEmpty, "\(screen): \(found.count) accessibility issue(s): \(found.joined(separator: "; "))")
    }

    func testAPlayerBuildsAChain() throws {
        let newChain = app.buttons["New chain"]
        XCTAssertTrue(newChain.waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        shot("1 the rack")
        try audit("the rack")

        newChain.tap()
        let search = app.searchFields.firstMatch
        XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
        sleep(3)   // (the pictures come in)
        shot("2 the add sheet")
        try audit("the add sheet")   // (before typing: the keyboard's own suggestions are not the sheet's)
        search.tap()
        search.typeText("Braids")
        let braids = app.descendants(matching: .any)["rack.add.braids"].firstMatch
        XCTAssertTrue(braids.waitForExistence(timeout: 20), "Braids is not offered in the add sheet")
        braids.tap()

        let loading = app.staticTexts["Loading Braids…"]
        let panel = app.webViews.firstMatch
        XCTAssertTrue(panel.waitForExistence(timeout: 60), "no panel for the new chain")
        let gone = NSPredicate(format: "exists == false")
        expectation(for: gone, evaluatedWith: loading)
        waitForExpectations(timeout: 90)
        shot("3 the chain with Braids")

        // Panel | Sounds, back and forth: each shows what it names, however often it is pressed (build 5 reloaded the page
        // with Enter, which turned the list the other way from the second press on: 2026-12-20)
        let show = app.segmentedControls.containing(.button, identifier: "Panel").firstMatch
        XCTAssertTrue(show.waitForExistence(timeout: 10), "no Panel | Sounds switch")
        func seen(_ which: String) -> [UInt8] {
            show.buttons[which].tap()
            sleep(3)   // (Pung draws the list or the panel; the window's stream carries it)
            return pixels(panel.screenshot().image)
        }
        let s1 = seen("Sounds"); shot("3b the sounds")
        let p1 = seen("Panel"); shot("3c the panel again")
        let s2 = seen("Sounds")
        let p2 = seen("Panel")
        XCTAssertGreaterThan(apart(s1, p1), 0.05, "Sounds and Panel show the same")
        XCTAssertLessThan(apart(s1, s2), apart(s1, p1) / 3, "Sounds the second time is not the list")
        XCTAssertLessThan(apart(p1, p2), apart(s1, p1) / 3, "Panel the second time is not the panel")


        // duplicated from its row's menu
        let row = app.cells.containing(.staticText, identifier: "Braids").firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10))
        row.press(forDuration: 1.2)
        app.buttons["Duplicate"].tap()
        XCTAssertTrue(app.staticTexts["Braids 2"].waitForExistence(timeout: 30), "the duplicate did not appear")
        shot("4 duplicated")

        // the Rack: every chain at once (the overview took the Mixer's place, the owner, 2026-12-20)
        let view = app.segmentedControls.containing(.button, identifier: "Keys").firstMatch
        XCTAssertTrue(view.waitForExistence(timeout: 10), "no Rack | Keys | Chain")
        view.buttons["Rack"].tap()
        let units = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'rack.unit.'"))
        XCTAssertTrue(units.firstMatch.waitForExistence(timeout: 10), "no units in the Rack")
        XCTAssertGreaterThanOrEqual(units.count, 3, "every chain a unit (Chain 1, Braids, Braids 2)")
        shot("5 the rack: every chain at once")
        try audit("the rack overview")

        // an Audio FX on Braids 2 with the sections' rail open beside the Rack, the narrowest the Rack gets (build 7 in
        // landscape beside the sidebar: the path pushed level, M, S and the way in out of the window, 2026-12-20)
        app.buttons["Add an Audio FX to Braids 2"].tap()
        let fxSearch = app.searchFields.firstMatch
        XCTAssertTrue(fxSearch.waitForExistence(timeout: 20), "no add sheet for an Audio FX")
        fxSearch.tap(); fxSearch.typeText("Ducker")
        let ducker = app.descendants(matching: .any)["rack.add.ducker"].firstMatch
        XCTAssertTrue(ducker.waitForExistence(timeout: 20), "Ducker is not offered for an Audio FX")
        ducker.tap()
        sleep(3)
        view.buttons["Rack"].tap()
        XCTAssertTrue(until(30) { self.app.staticTexts["Ducker"].exists }, "no Ducker in Braids 2's unit")
        let win = app.windows.firstMatch.frame
        let ways = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Open '")).allElementsBoundByIndex
        XCTAssertGreaterThanOrEqual(ways.count, 3, "every unit has its way in")
        for w in ways { XCTAssertLessThanOrEqual(w.frame.maxX, win.maxX + 0.5, "\(w.label) is outside the window: \(w.frame) in \(win)") }
        shot("5a an Audio FX, the sections open beside")
        try audit("the rack with an audio fx")

        // the sections folded to icons, and open again (the owner, on build 7)
        let rack = app.buttons["section.rack"]
        let wide = rack.frame.width
        app.buttons["section.fold"].tap()
        XCTAssertTrue(until { rack.frame.width < 80 && rack.frame.width < wide }, "the rail did not fold to icons: \(rack.frame)")
        XCTAssertEqual(rack.label, "Rack", "a folded section keeps its name for VoiceOver")
        shot("5a' the sections as icons")
        try audit("the sections as icons")
        app.buttons["section.fold"].tap()
        XCTAssertTrue(until { rack.frame.width >= wide - 1 }, "the rail did not open again")

        // a unit chosen, then muted and soloed from a keyboard, as the bar's shortcuts have it, and let go again
        let unit = { units.matching(NSPredicate(format: "label BEGINSWITH 'Braids 2'")).firstMatch }
        unit().coordinate(withNormalizedOffset: CGVector(dx: 0.08, dy: 0.12)).tap()   // (its name, top left: its Sound is the way in)
        app.typeKey("m", modifierFlags: [])
        XCTAssertTrue(until { unit().label.contains("muted") }, "M did not mute the chosen chain: \(unit().label)")
        app.typeKey("m", modifierFlags: [])
        XCTAssertTrue(until { !unit().label.contains("muted") }, "M again did not let it sound")
        app.typeKey("s", modifierFlags: [])
        XCTAssertTrue(until { unit().label.contains("solo") }, "S did not solo the chosen chain: \(unit().label)")
        shot("5b a chain soloed")
        app.typeKey("s", modifierFlags: [])
        XCTAssertTrue(until { !unit().label.contains("solo") }, "S again did not let the others sound")

        // ↑ and ↓ move the choice through the chains
        app.typeKey(.upArrow, modifierFlags: [])
        XCTAssertTrue(until { !unit().isSelected }, "↑ did not choose the chain above")
        app.typeKey(.downArrow, modifierFlags: [])
        XCTAssertTrue(until { unit().isSelected }, "↓ did not choose Braids 2 again")

        // into the chain (→) and back to the Rack
        app.typeKey(.rightArrow, modifierFlags: [])
        XCTAssertTrue(app.webViews.firstMatch.waitForExistence(timeout: 20), "→ did not open the chosen chain")
        view.buttons["Rack"].tap()
        XCTAssertTrue(unit().waitForExistence(timeout: 10), "back in the Rack")

        // Keys: Braids 2's zone set by playing its lowest and highest key on the keys shown, then all keys again
        view.buttons["Keys"].tap()
        let band = { self.app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'rack.band.' AND label BEGINSWITH 'Braids 2'")).firstMatch }
        XCTAssertTrue(band().waitForExistence(timeout: 10), "no band for Braids 2 in Keys")
        band().tap()
        shot("6 keys")
        try audit("keys")
        app.buttons["Set the keys of Braids 2 by playing"].tap()
        let keyboard = app.descendants(matching: .any)["rack.keyboard"]
        keyboard.coordinate(withNormalizedOffset: CGVector(dx: 0.30, dy: 0.9)).tap()
        keyboard.coordinate(withNormalizedOffset: CGVector(dx: 0.62, dy: 0.9)).tap()
        XCTAssertTrue(until { band().label.contains(" to ") }, "the zone was not set by playing: \(band().label)")
        shot("6b keys: a zone set by playing")
        app.buttons["Braids 2 plays all keys"].tap()
        XCTAssertTrue(until { band().label.contains("all keys") }, "All keys did not give the chain every key back")
    }

    /// Live on an iPad: each Pung Rack open in a host, from the note its instance keeps (RackLive.swift; the owner,
    /// 2026-12-20). Our own host (ios/hosttest-app, -hold; installed by ios/run-hosttest.sh) holds one with Braids while
    /// this app is in front; Live shows it, and no longer once the host has ended.
    func testLiveShowsTheRacksOpenInHosts() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        let host = XCUIApplication(bundleIdentifier: "live.pung.ios.hosttest")
        host.terminate()
        app.buttons["section.live"].tap()
        let empty = app.staticTexts["Nothing open in a host"]
        XCTAssertTrue(until(20) { empty.exists }, "Live is not empty with no host open")
        shot("live: nothing open")
        try audit("live, nothing open")
        host.launchArguments = ["-hold"]
        host.launch()
        sleep(5)
        app.activate()
        let card = app.descendants(matching: .any)["live.rack"]
        XCTAssertTrue(card.waitForExistence(timeout: 200), "the Rack held in a host never showed in Live")
        let braids = card.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS 'Braids'")).firstMatch
        XCTAssertTrue(until(120) { braids.exists }, "the held Rack's Braids is not in Live")
        XCTAssertTrue(app.staticTexts["One Pung Rack in a host"].exists, "Live does not count the held Rack")
        shot("live: a rack in a host")
        try audit("live, a rack in a host")
        host.terminate()
        XCTAssertTrue(until(30) { !card.exists }, "the Rack stayed in Live after its host ended")
        XCTAssertTrue(empty.exists, "Live did not say again that nothing is open")
        app.buttons["This app's own Rack"].tap()
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 10), "Live's way to the app's own Rack")
    }

    /// the Rack beside the sections, open and folded to icons, under Apple's audit: the quick check of the app's frame
    /// (the sections' rail came with build 8, 2026-12-20)
    func testTheRackBesideTheSections() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        let view = app.segmentedControls.containing(.button, identifier: "Keys").firstMatch
        XCTAssertTrue(view.waitForExistence(timeout: 10), "no Rack | Keys | Chain")
        view.buttons["Rack"].tap()
        sleep(2)
        shot("frame: the sections open")
        let master = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Master'")).firstMatch
        if master.exists {
            let at = XCTAttachment(screenshot: master.screenshot()); at.name = "frame: the master control"; at.lifetime = .keepAlways; add(at)
        }
        try audit("the rack, the sections open")
        app.buttons["section.fold"].tap()
        sleep(2)
        shot("frame: the sections as icons")
        try audit("the rack, the sections as icons")
        app.buttons["section.fold"].tap()
        // Chain: the bar stays where it is, Rack | Keys | Chain within reach, and no second sidebar button (build 7: the
        // chain list folded, the bar slid up behind the sections, 2026-12-20)
        view.buttons["Chain"].tap()
        sleep(2)
        shot("frame: chain")
        XCTAssertTrue(view.buttons["Rack"].isHittable && view.buttons["Keys"].isHittable, "Rack | Keys | Chain out of reach in Chain")
        XCTAssertGreaterThan(view.frame.minY, 20, "the Rack's bar slid up under the status bar in Chain: \(view.frame)")
        XCTAssertFalse(app.buttons["ToggleSidebar"].exists, "Chain shows a sidebar button of its own beside the sections'")
        try audit("chain beside the sections")
        view.buttons["Keys"].tap()
        XCTAssertTrue(app.descendants(matching: .any)["rack.keyboard"].waitForExistence(timeout: 10), "Keys could not be reached from Chain")
    }

    /// waits up to ten seconds for what Pung has to answer first
    private func until(_ timeout: TimeInterval = 10, _ ok: () -> Bool) -> Bool {
        let end = Date().addingTimeInterval(timeout)
        while Date() < end { if ok() { return true }; usleep(250_000) }
        return ok()
    }

    /// the Rack as the owner sees it, for him: one chain, four, eight, sixteen, and Keys, in the look the run names
    /// (TEST_RUNNER_PUNG_LOOK=dark|light, given to the app as -pung-look: neither XCUIDevice's appearance nor the
    /// simulator's own reached the app in a test run). Portrait only: a simulator turned for a test draws half a window
    /// (2026-12-20)
    func testTheRackOverviewForTheOwner() throws {
        let look = ProcessInfo.processInfo.environment["PUNG_LOOK"] ?? "light"
        app.terminate()
        app.launchArguments += ["-pung-look", look]   // (the app takes it: PungApp.testLook)
        app.launch()
        let newChain = app.buttons["New chain"]
        XCTAssertTrue(newChain.waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        let view = app.segmentedControls.containing(.button, identifier: "Keys").firstMatch
        func looks(_ name: String) {
            sleep(2)
            shot("overview \(name) portrait \(look)")
        }
        looks("1 chain, empty")

        newChain.tap()
        let search = app.searchFields.firstMatch
        XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
        search.tap()
        search.typeText("Braids")
        let braids = app.descendants(matching: .any)["rack.add.braids"].firstMatch
        XCTAssertTrue(braids.waitForExistence(timeout: 20))
        braids.tap()
        XCTAssertTrue(app.webViews.firstMatch.waitForExistence(timeout: 60), "the new chain did not open")
        // how many chains, as the bar says it (a list makes cells only for the rows it shows)
        func chains() -> Int {
            let t = app.staticTexts.matching(NSPredicate(format: "label MATCHES '^[0-9]+ chains?$'")).firstMatch
            return t.exists ? Int(t.label.split(separator: " ")[0]) ?? 0 : 0
        }
        func grow(to n: Int) {
            while chains() < n {
                let was = chains()
                app.typeKey("d", modifierFlags: .command)
                XCTAssertTrue(until(90) { chains() > was }, "⌘D did not duplicate the chain (\(was) chains)")
                if chains() <= was { return }
            }
        }
        grow(to: 3)
        view.buttons["Keys"].tap()
        sleep(2)
        shot("keys 3 chains portrait \(look)")
        try audit("keys, three chains")
        for n in [4, 8, 12, 16] {
            view.buttons["Chain"].tap()
            grow(to: n)
            view.buttons["Rack"].tap()
            sleep(2)
            looks("\(n) chains")
            try audit("the rack overview, \(n) chains")
            // every chain in view, none scrolled out: the units fill the window
            let units = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'rack.unit.'"))
            let shown = (0..<units.count).filter { units.element(boundBy: $0).isHittable }.count
            XCTAssertEqual(shown, n, "\(n) chains: \(shown) units in view")
        }
        view.buttons["Keys"].tap()
        sleep(2)
        shot("keys 16 chains portrait \(look)")
        try audit("keys, sixteen chains")
    }

    /// a drag that starts on an instrument's panel turns its control and moves nothing else: the chain's view around it
    /// stays where it is (build 5 scrolled it with every turn: the owner on his iPad, 2026-12-20). With the largest text,
    /// so that the view can scroll at all; a drag beside the panel shows it does.
    func testADragOnThePanelIsTheInstruments() throws {
        let newChain = app.buttons["New chain"]
        XCTAssertTrue(newChain.waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        newChain.tap()
        let search = app.searchFields.firstMatch
        XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
        search.tap()
        search.typeText("Braids")
        let braids = app.descendants(matching: .any)["rack.add.braids"].firstMatch
        XCTAssertTrue(braids.waitForExistence(timeout: 20), "Braids is not offered in the add sheet")
        braids.tap()
        let panel = app.webViews.firstMatch
        XCTAssertTrue(panel.waitForExistence(timeout: 60), "no panel for the new chain")
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.staticTexts["Loading Braids…"])
        waitForExpectations(timeout: 90)
        sleep(2)
        // first the chain's view scrolled from beside the panel until the panel is on screen (at this text size it starts
        // below the window's edge, where a drag up is iOS's way home): the view CAN scroll, so the check after means something
        let win = app.windows.firstMatch.frame
        let start = panel.frame
        let side = app.windows.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.8, dy: 0.45))
        for _ in 0..<4 where panel.frame.maxY > win.maxY - 80 {
            side.press(forDuration: 0.15, thenDragTo: side.withOffset(CGVector(dx: 0, dy: -300)))
            sleep(1)
        }
        shot("the panel scrolled into view")
        XCTAssertLessThan(panel.frame.minY, start.minY - 20, "the chain's view does not scroll beside the panel: the check below would prove nothing")
        XCTAssertLessThan(panel.frame.maxY, win.maxY - 40, "the panel never came into view: \(panel.frame) in \(win)")
        // then a drag on the panel, the way the view could still go (back up): the instrument's, the view stays
        let before = panel.frame
        let on = panel.coordinate(withNormalizedOffset: CGVector(dx: 0.2, dy: 0.3))
        on.press(forDuration: 0.15, thenDragTo: on.withOffset(CGVector(dx: 0, dy: 260)))
        sleep(1)
        shot("drag on the panel")
        XCTAssertEqual(panel.frame.minY, before.minY, accuracy: 1, "a drag on the panel moved the view around it")
    }

    /// the iPad's own deployment site: the sections of Pung's own page, as every Pung has them, beside the Rack; Setup's
    /// Sharing offers the app's own sign-in (docs/PUNG-IOS.md, 5a)
    func testTheIPadsOwnSite() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        for (tab, says) in [("Instruments", "in the Pung app on this iPad"), ("Presets", "Your presets"),
                            ("Stacks", "Stacks"), ("Setup", "Among your deployments")] {
            let b = app.buttons["section.\(tab.lowercased())"]
            XCTAssertTrue(b.waitForExistence(timeout: 10), "no \(tab) tab")
            b.tap()
            let seen = app.webViews.staticTexts.containing(NSPredicate(format: "label CONTAINS[c] %@", says)).firstMatch
            XCTAssertTrue(seen.waitForExistence(timeout: 30), "\(tab) does not say \"\(says)\"")
            shot("site \(tab)")
        }
        let signIn = app.webViews.descendants(matching: .any).matching(NSPredicate(format: "label ==[c] %@", "Sign in with pung.live")).firstMatch
        XCTAssertTrue(signIn.waitForExistence(timeout: 10), "Setup offers no sign-in of the app's own")
        app.buttons["section.rack"].tap()
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 10), "back on the Rack")
    }

    /// Pung Sync on an iPad, end to end (docs/PUNG-IOS.md, 5a), against the stage (site/tests/stage: the real account
    /// service, a staging site and Bo's two Mac Pungs): Setup's sign-in, pung.live's own sheet, Bo signs in, the iPad
    /// joins his account in the same motion, the app says what iOS will ask, and Setup then lists Bo's other Pungs.
    /// Run by ios/run-synctest.sh (it hands the stage's addresses and key over as TEST_RUNNER_ variables).
    func testAnIPadJoinsItsPlayersAccount() throws {
        let env = ProcessInfo.processInfo.environment
        guard let site = env["PUNG_STAGE_SITE"], let acc = env["PUNG_STAGE_ACCOUNT"], let key = env["PUNG_STAGE_KEY"] else {
            throw XCTSkip("no stage: ios/run-synctest.sh runs this")
        }
        app.terminate()
        app.launchArguments = ["-pung-uitest"]
        app.launchEnvironment = ["PUNG_SITE_ORIGIN": site, "PUNG_ACCOUNT_URL": acc, "PUNG_INDEX_URL": env["PUNG_STAGE_INDEX"] ?? "",
                                 "PUNG_GRANT_KEY": key, "PUNG_NET_LOOPBACK": "1", "PUNG_NO_PORTMAP": "1", "PUNG_APP_BUILD": "test"]
        app.launch()
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        app.buttons["section.setup"].tap()
        let signIn = app.webViews.descendants(matching: .any).matching(NSPredicate(format: "label ==[c] %@", "Sign in with pung.live")).firstMatch
        XCTAssertTrue(signIn.waitForExistence(timeout: 60), "no sign-in in Setup")
        signIn.tap()
        // iOS: "Pung wants to use 127.0.0.1 to sign in" (asked by the app's own alert, or the system's)
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let end = Date().addingTimeInterval(20)
        var asked = false
        while Date() < end && !asked {
            for c in [app.alerts.buttons["Continue"], springboard.alerts.buttons["Continue"], app.buttons["Continue"], springboard.buttons["Continue"]] where c.exists {
                c.tap(); asked = true; break
            }
            if !asked { sleep(1) }
        }
        shot("sync 1 the sign-in sheet")
        // pung.live's own sheet: its sign-in, as on every page of it (the sheet's web content is the app's, or the
        // Safari service's that shows it)
        let sheet = XCUIApplication(bundleIdentifier: "com.apple.SafariViewService")
        // signed in on pung.live already (Safari's sign-in, which the sheet shares): nothing is asked, the iPad joins
        // and the sheet goes back by itself. Else pung.live's own sign-in shows, and Bo signs in there.
        let mailish = NSPredicate(format: "label CONTAINS[c] 'mail' OR placeholderValue CONTAINS[c] 'mail' OR identifier == 'ac-email'")
        let go = app.buttons["Continue"].firstMatch
        var email: XCUIElement?
        let until = Date().addingTimeInterval(45)
        while Date() < until && email == nil && !go.exists {
            for q in [sheet.textFields.matching(mailish), app.textFields.matching(mailish), sheet.textFields] where q.firstMatch.exists {
                email = q.firstMatch; break
            }
            if email == nil { sleep(1) }
        }
        // a field the page focused itself may not take a tap while the sheet is still sliding in: tapped once it can be,
        // else typed into as it stands (it has the keyboard)
        func focus(_ f: XCUIElement) {
            let until = Date().addingTimeInterval(5)
            while Date() < until && !f.isHittable { usleep(250_000) }
            if f.isHittable { f.tap() }
        }
        if let email {
            focus(email)
            email.typeText(env["PUNG_STAGE_EMAIL"] ?? "bo@stage.example")
            shot("sync 1b the address typed")
            var pass = sheet.secureTextFields.firstMatch
            if !pass.exists { pass = app.secureTextFields.firstMatch }
            focus(pass)
            pass.typeText(env["PUNG_STAGE_PASSWORD"] ?? "a long stage password")
            shot("sync 1c the password typed")
            let submit = [sheet.buttons["Sign in"], app.buttons["Sign in"]].first { $0.exists }
            if let submit { submit.tap() } else { pass.typeText("\n") }
        } else {
            print("signed in on pung.live already: nothing asked")
        }
        shot("sync 2 signed in")
        // iOS may offer to keep the password ("Save Password?"): a player answers it, and so does this test; the
        // sheet then goes back to the app
        let back = Date().addingTimeInterval(90)
        while Date() < back && !go.exists {
            // (the alert is the app's: answered there. Reached through the sheet's process, XCTest takes it for an
            // interruption, dismisses it itself and fails the tap that found it)
            for b in [app.alerts.buttons["Not Now"], springboard.alerts.buttons["Not Now"]] where b.exists { b.tap(); break }
            sleep(1)
        }
        XCTAssertTrue(go.exists, "the app did not come back from the sign-in")
        shot("sync 3 one more thing")
        go.tap()
        let ok = app.alerts["In step"].buttons["OK"]
        XCTAssertTrue(ok.waitForExistence(timeout: 60), "the iPad did not join: \(app.alerts.firstMatch.debugDescription.prefix(300))")
        ok.tap()
        // Setup lists Bo's other Pungs (their names, as the account has them: site/tests/stage/player.py)
        let other = app.webViews.staticTexts.containing(NSPredicate(format: "label CONTAINS %@", "'s Pung")).firstMatch
        XCTAssertTrue(other.waitForExistence(timeout: 90), "Setup does not list the account's other Pungs")
        shot("sync 4 setup in step")
        // the app stays open while ios/synccheck.py checks from outside what went where (it leaves a mark when done)
        if let done = env["PUNG_STAGE_DONE"] {
            let end = Date().addingTimeInterval(600)
            while Date() < end && !FileManager.default.fileExists(atPath: done) { sleep(2) }
        }
        shot("sync 5 after the checks")
    }

    /// the picture's pixels, small (grey, 96 x 16: the panel's shape), for comparing what a view shows
    private func pixels(_ img: UIImage) -> [UInt8] {
        let w = 96, h = 16
        var out = [UInt8](repeating: 0, count: w * h)
        guard let cg = img.cgImage, let ctx = CGContext(data: &out, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w,
                                                       space: CGColorSpaceCreateDeviceGray(), bitmapInfo: CGImageAlphaInfo.none.rawValue) else { return out }
        ctx.interpolationQuality = .medium
        ctx.draw(cg, in: CGRect(x: 0, y: 0, width: w, height: h))
        return out
    }

    /// how far apart two pictures are: the mean difference of their pixels, 0 to 1
    private func apart(_ a: [UInt8], _ b: [UInt8]) -> Double {
        guard a.count == b.count, !a.isEmpty else { return 1 }
        return Double(zip(a, b).reduce(0) { $0 + abs(Int($1.0) - Int($1.1)) }) / Double(a.count) / 255
    }
}
