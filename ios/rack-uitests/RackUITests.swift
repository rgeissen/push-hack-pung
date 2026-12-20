// The Pung Rack's native face driven as a player drives it (docs/PUNG-IOS.md): the app launched in the iPad simulator,
// a chain added with an instrument through the add sheet, its panel drawn, the chain duplicated, the Mixer opened, a
// screenshot at each step (kept in the result), and Apple's accessibility audit over each screen.
//
//   xcodebuild test -project ios/Pung.xcodeproj -scheme RackUITests -destination 'platform=iOS Simulator,name=Pung iPad'
import XCTest

final class RackUITests: XCTestCase {
    let app = XCUIApplication()

    override func setUp() {
        continueAfterFailure = true   // (an audit's findings are all said; a step that cannot go on stops by its own guard)
        app.launchArguments = ["-pung-uitest"]   // (a rack of its own, fresh: the app's own is left alone)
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

        // duplicated from its row's menu
        let row = app.cells.containing(.staticText, identifier: "Braids").firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10))
        row.press(forDuration: 1.2)
        app.buttons["Duplicate"].tap()
        XCTAssertTrue(app.staticTexts["Braids 2"].waitForExistence(timeout: 30), "the duplicate did not appear")
        shot("4 duplicated")

        app.buttons["Mixer"].tap()
        XCTAssertTrue(app.staticTexts["Master"].waitForExistence(timeout: 10))
        shot("5 the mixer")
        try audit("the mixer")
    }

    /// the iPad's own deployment site: the sections of Pung's own page, as every Pung has them, beside the Rack; Setup's
    /// Sharing offers the app's own sign-in (docs/PUNG-IOS.md, 5a)
    func testTheIPadsOwnSite() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        for (tab, says) in [("Live", "Pung"), ("Instruments", "in the Pung app on this iPad"), ("Presets", "Your presets"),
                            ("Stacks", "Stacks"), ("Setup", "Among your deployments")] {
            let b = app.buttons[tab].firstMatch
            XCTAssertTrue(b.waitForExistence(timeout: 10), "no \(tab) tab")
            b.tap()
            let seen = app.webViews.staticTexts.containing(NSPredicate(format: "label CONTAINS[c] %@", says)).firstMatch
            XCTAssertTrue(seen.waitForExistence(timeout: 30), "\(tab) does not say \"\(says)\"")
            shot("site \(tab)")
        }
        let signIn = app.webViews.descendants(matching: .any).matching(NSPredicate(format: "label ==[c] %@", "Sign in with pung.live")).firstMatch
        XCTAssertTrue(signIn.waitForExistence(timeout: 10), "Setup offers no sign-in of the app's own")
        app.buttons["Rack"].firstMatch.tap()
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
        app.buttons["Setup"].firstMatch.tap()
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
}
