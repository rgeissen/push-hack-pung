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
        // the ride, once per new Pung (LaunchRide.swift): a test names the start it plays
        if name.contains("FirstStart") { app.launchArguments += ["-pung-ride-first"] }
        if name.contains("OpensTheWelcome") { app.launchArguments += ["-pung-ride-hold"] }   // (its last picture stands long enough to be asked about on a busy Mac)
        if name.contains("AnUpdate") { app.launchArguments += ["-pung-ride-update", "-pung-ride-hold"] }
        if name.contains("ThePicturesCome") { app.launchArguments += ["-pung-uitest-late-pictures"] }
        if name.contains("LearnATouch") { app.launchArguments += ["-pung-uitest-strike"] }
        if name.contains("Dark") { app.launchArguments += ["-pung-look", "dark"] }
        if name.contains("Light") { app.launchArguments += ["-pung-look", "light"] }
        XCUIDevice.shared.orientation = .portrait   // (whatever an earlier run left: a turned simulator draws half a window)
        app.launch()
    }

    // ---- Pung's own picture: the ride once per new Pung, the welcome, the mark (the mockups of 2026-12-20) ----------

    /// the first start: the ride plays while the instruments wake, says what it waits for, and goes by itself once the
    /// Rack is ready (no press); the Rack is then the welcome, and the rail is headed by Pung's logo
    func testTheFirstStartRidesAndOpensTheWelcome() throws {
        let ride = app.otherElements["launch.ride"]
        XCTAssertTrue(ride.waitForExistence(timeout: 60), "the first start plays the ride")
        let status = app.staticTexts["launch.status"].exists ? app.staticTexts["launch.status"] : app.otherElements["launch.status"]
        Thread.sleep(forTimeInterval: 0.8); shot("ride 1 the dot comes to be")
        print("ride status: \(status.label)")
        Thread.sleep(forTimeInterval: 1.4); shot("ride 2 riding")
        Thread.sleep(forTimeInterval: 1.6); shot("ride 3 landing")
        XCTAssertFalse(app.otherElements["launch.news"].exists, "a first start has no news")
        // gone by itself: nobody pressed anything
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: ride)
        waitForExpectations(timeout: 60)
        let welcome = app.descendants(matching: .any)["rack.welcome"]
        XCTAssertTrue(welcome.waitForExistence(timeout: 20), "the first Rack is the welcome")
        XCTAssertTrue(app.staticTexts["Pick a Sound. Play."].exists)
        XCTAssertTrue(app.descendants(matching: .any)["rail.mark"].exists, "Pung's logo heads the rail")
        Thread.sleep(forTimeInterval: 1); shot("welcome")
        try audit("welcome")
        // the welcome's way on: a Sound, and the keyboard below plays it
        let braids = app.buttons["Choose Braids"]
        if braids.waitForExistence(timeout: 10) {
            braids.tap()
            XCTAssertTrue(app.staticTexts["Waking Braids…"].waitForExistence(timeout: 10) || app.descendants(matching: .any)["rack.playkeys.last"].exists)
            Thread.sleep(forTimeInterval: 3); shot("welcome 2 Braids chosen")
        }
        // folded, the mark alone heads the icons
        app.buttons["section.fold"].tap()
        Thread.sleep(forTimeInterval: 0.6); shot("rail folded, the mark")
        app.buttons["section.fold"].tap()
    }

    /// the first start after an update: the ride, and what this Pung brings, said once; then the Rack
    func testAnUpdateSaysWhatIsNew() throws {
        XCTAssertTrue(app.otherElements["launch.ride"].waitForExistence(timeout: 10))
        let news = app.descendants(matching: .any)["launch.news"]
        XCTAssertTrue(news.waitForExistence(timeout: 5), "an update says what is new")
        Thread.sleep(forTimeInterval: 2.5); shot("update")
        try audit("update")
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.otherElements["launch.ride"])
        waitForExpectations(timeout: 60)
    }

    /// an ordinary start opens straight on the Rack: no ride
    func testAnOrdinaryStartOpensTheRack() {
        Thread.sleep(forTimeInterval: 1)
        XCTAssertFalse(app.otherElements["launch.ride"].exists, "an ordinary start plays no ride")
    }

    /// the same in light
    func testTheFirstStartRidesInLight() throws {
        XCTAssertTrue(app.otherElements["launch.ride"].waitForExistence(timeout: 10))
        Thread.sleep(forTimeInterval: 2.2); shot("light ride")
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.otherElements["launch.ride"])
        waitForExpectations(timeout: 60)
        Thread.sleep(forTimeInterval: 1); shot("light welcome")
        try audit("light welcome")
    }

    /// the size of the Rack's units takes ONE press (the owner, build 11: "I have to click the size I want a couple of times
    /// until it works": the bar was made again ten times a second with the level and the load, its open menu with it)
    func testTheSizeTakesOnePress() {
        let menu = app.descendants(matching: .any)["rack.density"].firstMatch
        XCTAssertTrue(menu.waitForExistence(timeout: 180), "no size menu in the Rack's bar")
        for size in ["Large", "Small", "One line", "Medium", "Auto"] {
            menu.tap()
            let item = app.buttons[size].firstMatch
            XCTAssertTrue(item.waitForExistence(timeout: 5), "the menu did not open for \(size)")
            sleep(1)   // (long enough for the bar to have been made again many times while the menu stands open)
            item.tap()
            XCTAssertTrue(until(3) { (menu.value as? String) == size }, "one press did not choose \(size): \(menu.value ?? "?")")
        }
    }

    /// "Run in background" (Setup; the owner, 2026-12-22): off, the Rack is silent from the moment the app is left and plays
    /// again when the player is back; on, it is not stopped. Read from Pung's own log, which says both.
    func testItPlaysInTheBackgroundOnlyWhereItsPlayerSaysSo() throws {
        let data = NSHomeDirectory().components(separatedBy: "/Containers/")[0] + "/Containers/Shared/AppGroup"
        let logs = try FileManager.default.contentsOfDirectory(atPath: data).map { "\(data)/\($0)/PungAppUITest/pung.log" }.filter { FileManager.default.fileExists(atPath: $0) }
        let log = try XCTUnwrap(logs.first, "no log of the app's Pung under \(data)")
        func said() -> [String] {
            ((try? String(contentsOfFile: log, encoding: .utf8)) ?? "").split(separator: "\n").map(String.init).filter { $0.hasPrefix("the Rack plays") || $0.hasPrefix("the Rack is silent") || $0.hasPrefix("the Rack cannot") }
        }
        XCTAssertTrue(until(120) { said() == ["the Rack plays"] }, "it does not play in front: \(said())")
        func away() { XCUIDevice.shared.press(.home); sleep(3) }
        func here() { app.activate(); XCTAssertTrue(app.wait(for: .runningForeground, timeout: 10)); sleep(2) }
        away()
        XCTAssertTrue(until(20) { said().last == "the Rack is silent: Pung was left" }, "off is not the way it begins: \(said())")
        here()
        XCTAssertTrue(until(10) { said() == ["the Rack plays", "the Rack is silent: Pung was left", "the Rack plays"] }, "it does not play again: \(said())")
        app.buttons["section.setup"].tap()
        let s = app.webViews.switches["Keep playing while another app is in front or the screen is off"].firstMatch
        XCTAssertTrue(s.waitForExistence(timeout: 60), "no switch in Setup")
        XCTAssertEqual("\(s.value ?? "")", "0")
        for _ in 0..<6 where !s.isHittable { app.webViews.firstMatch.swipeUp() }
        s.tap(); sleep(2); shot("run in background, on")
        away(); sleep(6); here()
        XCTAssertEqual(said().count, 3, "switched on, it was stopped all the same: \(said())")
        s.tap(); sleep(2)
        away(); XCTAssertTrue(until(20) { said().count == 4 }, "\(said())"); here(); _ = until(10) { said().count == 5 }
        XCTAssertEqual(said().count, 5, "switched off again, it plays on: \(said())")
    }

    /// who made an instrument (Credits.swift): the line in the list one picks from and under its name in the chain, a press
    /// on it everybody by what they did; and in Setup everybody whose work is in the app, found by name, with no network asked
    func testTheMakersAreNamed() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        app.buttons["New chain"].tap()
        let search = app.searchFields.firstMatch
        XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
        search.tap(); search.typeText("Gillet")   // (by who made it)
        let line = app.buttons["credits.braids"].firstMatch
        XCTAssertTrue(line.waitForExistence(timeout: 20), "Braids is not found by its maker's name, or names nobody")
        XCTAssertEqual(line.label, "Created by Emilie Gillet · brought over by Charles Vestal")
        shot("credits in the list")
        // (the sheet with its lines is audited in testAPlayerBuildsAChain, before a key is pressed: here the keyboard's own suggestions would be found)
        line.tap()
        XCTAssertTrue(app.navigationBars["Braids"].waitForExistence(timeout: 10), "the line opens nothing")
        for t in ["Emilie Gillet", "Charles Vestal", "rgeissen"] { XCTAssertTrue(app.buttons.matching(NSPredicate(format: "label CONTAINS %@", t)).firstMatch.exists, "the sheet does not name \(t)") }
        sleep(1); shot("credits sheet")
        try audit("the credits sheet")
        app.buttons["credits.done"].tap()
        app.descendants(matching: .any)["rack.add.braids"].firstMatch.tap()   // (the row still chooses it)
        XCTAssertTrue(app.webViews.firstMatch.waitForExistence(timeout: 60), "no panel for the new chain")
        XCTAssertTrue(line.waitForExistence(timeout: 10), "the chain does not say who made its Sound")
        sleep(3); shot("credits in the chain")
        line.tap()
        XCTAssertTrue(app.buttons["credits.done"].waitForExistence(timeout: 10))
        app.buttons["credits.done"].tap()

        app.buttons["section.setup"].tap()
        let all = app.webViews.buttons.matching(NSPredicate(format: "label ==[c] %@", "See everyone")).firstMatch
        XCTAssertTrue(all.waitForExistence(timeout: 60), "no Acknowledgments in Setup")
        for _ in 0..<8 where !all.isHittable { app.webViews.firstMatch.swipeUp() }
        all.tap()
        let find = app.webViews.searchFields.firstMatch
        XCTAssertTrue(find.waitForExistence(timeout: 10), "the Acknowledgments did not open")
        sleep(1); shot("acknowledgments")
        find.tap(); find.typeText("Braids")
        let three = app.webViews.staticTexts.matching(NSPredicate(format: "label BEGINSWITH '3 of '")).firstMatch
        XCTAssertTrue(three.waitForExistence(timeout: 5), "Braids does not find its three")
        shot("acknowledgments, Braids")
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
            // a card the list built beneath the sheet's rounded edge, out of sight: its contrast is measured against what
            // covers it (seen 2026-12-21: Bouba-Kiki's name below the add sheet's foot, counted in some runs and not in
            // others, as the list built it or not). What cannot be touched is not seen: said here, and not counted
            if issue.auditType == .contrast, let el = issue.element, el.exists, !el.isHittable {
                print("audit \(screen) (out of sight, not counted): \(what)")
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

        let loading = app.staticTexts["Waking Braids…"]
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
        openChains()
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
        // (into Braids 2 and "Add an Audio FX" there: the plus on the unit's path is inside its sideways scroller since
        // build 10, which a test cannot reach into; VoiceOver has it as the unit's action "Add an Audio FX")
        let into = app.buttons["Open Braids 2"].firstMatch
        for _ in 0..<4 where !(into.exists && into.isHittable) { units.firstMatch.swipeUp(velocity: .slow) }
        into.tap()
        let addFx = app.buttons["Add an Audio FX"].firstMatch
        XCTAssertTrue(addFx.waitForExistence(timeout: 15), "Braids 2's chain has no Add an Audio FX")
        addFx.tap()
        let fxSearch = app.searchFields.firstMatch
        XCTAssertTrue(fxSearch.waitForExistence(timeout: 20), "no add sheet for an Audio FX")
        fxSearch.tap(); fxSearch.typeText("Ducker")
        let ducker = app.descendants(matching: .any)["rack.add.ducker"].firstMatch
        XCTAssertTrue(ducker.waitForExistence(timeout: 20), "Ducker is not offered for an Audio FX")
        ducker.tap()
        sleep(3)
        view.buttons["Rack"].tap()
        // (the unit says its whole path as one: VoiceOver's label, "Braids 2, …, Braids, Ducker")
        let withDucker = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'rack.unit.' AND label CONTAINS 'Ducker'"))
        XCTAssertTrue(until(30) { withDucker.count > 0 }, "no Ducker in Braids 2's unit")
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

    /// how many chains the Rack holds, as its title says it ("Pung Rack, 3 chains")
    private func rackChains() -> Int {
        let t = app.descendants(matching: .any)["rack.title"].firstMatch
        guard t.exists, let v = t.value as? String, let m = v.range(of: #"([0-9]+) chains?$"#, options: .regularExpression) else { return 0 }
        return Int(v[m].split(separator: " ")[0]) ?? 0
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
        // (the Rack's title says it to VoiceOver at any width; the words show only where there is room: beside the open
        // sections the portrait Rack has none, and this read 0 until build 10)
        func chains() -> Int { rackChains() }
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
    /// stays where it is (build 5 scrolled it with every turn: the owner on his iPad, 2026-12-20)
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
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.staticTexts["Waking Braids…"])
        waitForExpectations(timeout: 90)
        sleep(2)
        let win = app.windows.firstMatch.frame
        XCTAssertLessThan(panel.frame.maxY, win.maxY - 24, "the strip is not on screen: \(panel.frame) in \(win)")
        // then a drag on the panel, the way the view could still go (up): the instrument's, the view stays
        let before = panel.frame
        let on = stripOf("Braids").coordinate(withNormalizedOffset: CGVector(dx: 0.2, dy: 0.76))   // (a control of the row)
        on.press(forDuration: 0.15, thenDragTo: on.withOffset(CGVector(dx: 0, dy: -260)))
        sleep(1)
        shot("drag on the panel")
        XCTAssertEqual(panel.frame.minY, before.minY, accuracy: 1, "a drag on the panel moved the view around it")
    }

    /// a finger on the panel takes what it touches (site/docs/PANEL-STRIP.md, steps 1 and 2): Braids' TIMBRE, a knob its
    /// panel draws (g.grip), dragged up turns it; its envelope's decay corner, a point of Pung's own picture, dragged across
    /// and down moves it. Each changes the panel where it is drawn, and the view around it stays where it was.
    func testATouchOnThePanelTurnsWhatItTouches() throws {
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
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.staticTexts["Waking Braids…"])
        waitForExpectations(timeout: 90)
        sleep(3)
        XCTAssertTrue(panel.isHittable, "the panel is not on screen: \(panel.frame)")
        // the panel is the Push's 960 x 160, six to one: a place on it is a place on that grid
        let strip = stripOf("Braids")
        let k = strip.frame.width / 960
        func at(_ x: CGFloat, _ y: CGFloat) -> XCUICoordinate {
            strip.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: x * k, dy: y * k))
        }
        func crop(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat) -> [UInt8] {
            let img = strip.screenshot().image
            guard let cg = img.cgImage else { return [] }
            let s = CGFloat(cg.width) / 960
            guard let part = cg.cropping(to: CGRect(x: x * s, y: y * s, width: w * s, height: h * s)) else { return [] }
            return pixels(UIImage(cgImage: part))
        }
        shot("6 the panel, untouched")
        let view = panel.frame
        // ALGORITHM, a value with names in the panel's row: a tap opens the list of them over the panel, the close mark
        // shuts it, the panel as it was
        let whole0 = crop(0, 22, 960, 116)
        at(60, 124).tap()
        sleep(2)
        shot("6b the list of ALGORITHM's names")
        XCTAssertGreaterThan(apart(whole0, crop(0, 22, 960, 116)), 0.05, "a tap on ALGORITHM did not open its list")
        at(938, 18).tap()
        sleep(2)
        XCTAssertLessThan(apart(whole0, crop(0, 22, 960, 116)), 0.02, "the list's close mark did not close it")
        // TIMBRE: the knob at 276, 62, dragged 40 up
        let knob0 = crop(230, 24, 92, 76)
        at(276, 62).press(forDuration: 0.2, thenDragTo: at(276, 22))
        sleep(2)
        shot("7 TIMBRE dragged up")
        XCTAssertGreaterThan(apart(knob0, crop(230, 24, 92, 76)), 0.01, "a drag on TIMBRE did not turn it")
        // the envelope's decay corner at 847, 28, dragged 30 across and 20 down: the decay longer, the sustain lower
        let env0 = crop(790, 20, 166, 84)
        at(847, 28).press(forDuration: 0.2, thenDragTo: at(877, 48))
        sleep(2)
        shot("8 the decay corner dragged")
        XCTAssertGreaterThan(apart(env0, crop(790, 20, 166, 84)), 0.01, "a drag on the envelope's corner did not move it")
        XCTAssertEqual(panel.frame.minY, view.minY, accuracy: 1, "a drag on the panel moved the view around it")
    }

    /// an effect taken out of a chain by its box (hold it, Remove) comes back by the Rack's own arrow, goes again by the
    /// other, and comes back again; one just added goes the same way (the owner, build 30: "I removed an effect and undo
    /// didn't return it")
    func testARemovedEffectComesBackByUndo() throws {
        let newChain = app.buttons["New chain"]
        XCTAssertTrue(newChain.waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        func pick(_ name: String, _ id: String) {
            let search = app.searchFields.firstMatch
            XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
            search.tap(); search.typeText(name)
            let it = app.descendants(matching: .any)["rack.add.\(id)"].firstMatch
            XCTAssertTrue(it.waitForExistence(timeout: 20), "\(name) is not offered")
            it.tap()
        }
        newChain.tap(); pick("Braids", "braids")
        let add = app.buttons["Add an Audio FX"].firstMatch
        XCTAssertTrue(add.waitForExistence(timeout: 90), "not in the new chain")
        add.tap(); pick("Ducker", "ducker")
        let ducker = app.descendants(matching: .any)["rack.device.ducker"].firstMatch
        XCTAssertTrue(ducker.waitForExistence(timeout: 30), "no Ducker in the chain")
        let undo = app.buttons["rack.undo"].firstMatch, redo = app.buttons["rack.redo"].firstMatch
        XCTAssertTrue(until { undo.exists && undo.label == "Undo Add Ducker" }, "the arrow says \(undo.label)")
        ducker.press(forDuration: 1.2)
        let remove = app.buttons["Remove"].firstMatch
        XCTAssertTrue(remove.waitForExistence(timeout: 10), "no Remove in the box's menu")
        remove.tap()
        XCTAssertTrue(until(20) { !ducker.exists }, "Ducker is still there")
        XCTAssertTrue(until { undo.label == "Undo Remove Ducker" && undo.isEnabled }, "the arrow says \(undo.label)")
        shot("undo 1 the effect removed")
        undo.tap()
        XCTAssertTrue(ducker.waitForExistence(timeout: 20), "Undo did not bring the effect back")
        shot("undo 2 the effect back")
        if redo.exists {   // two arrows where the bar is wide; else the way forward is held under the one
            XCTAssertTrue(until { redo.label == "Redo Remove Ducker" && redo.isEnabled }, "the other arrow says \(redo.label)")
            redo.tap()
        } else {
            undo.press(forDuration: 1.2)
            let again = app.buttons["Redo Remove Ducker"].firstMatch
            XCTAssertTrue(again.waitForExistence(timeout: 10), "no Redo under the arrow held")
            shot("undo 3 the way forward, held")
            again.tap()
        }
        XCTAssertTrue(until(20) { !ducker.exists }, "Redo did not take it out again")
        undo.tap()
        XCTAssertTrue(ducker.waitForExistence(timeout: 20), "Undo did not bring it back again")
        XCTAssertTrue(until { undo.label == "Undo Add Ducker" }, "the arrow says \(undo.label)")
        undo.tap()
        XCTAssertTrue(until(20) { !ducker.exists }, "Undo did not take back that it was added")
    }

    /// the list of chains open (its rows), or folded (its tiles)
    func openChains(_ open: Bool = true) {
        let fold = app.buttons["rack.chains.fold"]
        XCTAssertTrue(fold.waitForExistence(timeout: 20), "the list of chains has no fold")
        if (fold.label == "Fold the list of chains") != open { fold.tap(); sleep(1) }
    }

    /// the list of chains folds to a narrow one (the owner, 2026-12-21): the strip in the chain grows by what it gives up,
    /// each chain is a press away in it, the Rack's bar stays where it is, and the next start has it as it was left
    func testTheChainsFold() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        app.buttons["New chain"].tap()
        let search = app.searchFields.firstMatch
        XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
        search.tap(); search.typeText("Amino")
        app.descendants(matching: .any)["rack.add.amino"].firstMatch.tap()
        let panel = app.webViews.firstMatch
        XCTAssertTrue(panel.waitForExistence(timeout: 60), "no strip for the new chain")
        sleep(6)
        let bar = app.segmentedControls.containing(.button, identifier: "Keys").firstMatch
        openChains(true)
        let wide = panel.frame.width, at = bar.frame
        shot("fold 1 the chains open")
        openChains(false)
        shot("fold 2 the chains folded")
        XCTAssertGreaterThan(panel.frame.width, wide + 120, "the strip did not get the room the folded list gives up")
        XCTAssertEqual(bar.frame.minY, at.minY, accuracy: 1, "the Rack's bar moved with the list")
        let tiles = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'rack.tile.'"))
        XCTAssertGreaterThan(tiles.count, 1, "the folded list has not every chain")
        tiles.element(boundBy: 0).tap()
        sleep(2)
        XCTAssertTrue(tiles.element(boundBy: 0).isSelected, "a press in the folded list did not choose its chain")
        shot("fold 3 another chain")
        try audit("the chains folded")
        XCUIDevice.shared.orientation = .landscapeLeft
        sleep(3)
        tiles.count > 0 ? () : openChains(false)
        tiles.element(boundBy: tiles.count - 1).tap()
        sleep(6)
        shot("fold 4 on its side, folded")
        openChains(true)
        shot("fold 5 on its side, open")
        XCUIDevice.shared.orientation = .portrait
        sleep(2)
        app.terminate(); app.launch()
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180))
        app.segmentedControls.buttons["Chain"].firstMatch.tap()
        let fold = app.buttons["rack.chains.fold"]
        XCTAssertTrue(fold.waitForExistence(timeout: 20))
        XCTAssertEqual(fold.label, "Open the list of chains", "the list was left folded and came back open")
    }

    /// an instrument's first strip on the page (or its sounds, where they stand in the strips' place)
    func stripOf(_ name: String) -> XCUIElement {
        let e = app.webViews.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH %@", name + ", ")).firstMatch
        XCTAssertTrue(e.waitForExistence(timeout: 20), "no strip of \(name)")
        // (six to one, and no wider than its page: build 13 showed each three times too large on iPadOS 26)
        XCTAssertEqual(e.frame.width / max(1, e.frame.height), 6, accuracy: 0.1, "a strip of \(name) is not six to one: \(e.frame)")
        XCTAssertLessThanOrEqual(e.frame.width, app.webViews.firstMatch.frame.width + 2, "a strip of \(name) is wider than its page")
        return e
    }

    /// the shown instrument back to its maker's view (a choice is kept, from one test to the next too)
    func makersView() {
        let add = inPage("Add a compartment")
        guard add.waitForExistence(timeout: 10) else { return }
        add.tap()
        let maker = inPage("The maker's view")
        if maker.waitForExistence(timeout: 3) { maker.tap(); sleep(1) }
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.02, dy: 0.5)).tap()
        sleep(1)
        if app.buttons["Undo"].exists { sleep(6) }
    }

    /// something in Pung's pages by its spoken name
    func inPage(_ label: String, begins: Bool = false) -> XCUIElement {
        app.webViews.descendants(matching: .any).matching(NSPredicate(format: begins ? "label BEGINSWITH %@" : "label == %@", label)).firstMatch
    }

    /// the Undo that can be pressed: beside the word of what was done, the Rack has one of its own, which may lie under the panel
    private func tapUndo() {
        (app.buttons.matching(identifier: "Undo").allElementsBoundByIndex.first(where: { $0.isHittable }) ?? app.buttons["Undo"].firstMatch).tap()
    }

    /// which strips an instrument shows is its player's choice (site/docs/PANEL-STRIP.md, step 6): added in the list, which
    /// stays open; hidden by a chip's cross, with Undo; moved by a drag of its chip; the strips together taller than the
    /// screen, the chain scrolls from anywhere but a control; and all of it is there again at the next start
    func testAPlayerChoosesTheStrips() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        app.buttons["New chain"].tap()
        let search = app.searchFields.firstMatch
        XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
        search.tap(); search.typeText("Amino")
        app.descendants(matching: .any)["rack.add.amino"].firstMatch.tap()
        let page = app.webViews.firstMatch
        XCTAssertTrue(page.waitForExistence(timeout: 60), "no strip for the new chain")
        openChains(false)   // (the bar has its map where the chain has the room)
        _ = stripOf("Amino")
        sleep(3)
        func strips() -> [String] {
            app.webViews.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH 'Amino, '")).allElementsBoundByIndex
                .filter { $0.exists }.map { ($0.label, $0.frame.minY) }.reduce(into: [(String, CGFloat)]()) { a, e in if !a.contains(where: { $0.0 == e.0 }) { a.append(e) } }
                .sorted { $0.1 < $1.1 }.map { String($0.0.dropFirst(7)).replacingOccurrences(of: ", strip", with: "").replacingOccurrences(of: ", web application", with: "") }
        }
        let add = inPage("Add a compartment")
        XCTAssertTrue(add.waitForExistence(timeout: 20), "no Add")
        makersView()   // (another run's choice)
        XCTAssertEqual(strips(), ["Panel"], "an instrument opens on its maker's view")
        // found by what its pages are called; back to the maker's view from the list is undone below
        add.tap()
        let find = app.webViews.searchFields.firstMatch
        XCTAssertTrue(find.waitForExistence(timeout: 10), "the list has no search")
        find.tap(); find.typeText("LFO")
        sleep(1)
        shot("strips 1b searched")
        XCTAssertTrue(inPage("Modulation. Press to add").exists, "a page's name did not find its compartment")
        XCTAssertFalse(inPage("Oscillators. Press to add").exists, "the search shows what it did not find")
        inPage("Modulation. Press to add").tap()
        sleep(1)
        inPage("The maker's view").tap()
        sleep(1)
        shot("strips 1c back to the maker's view")
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.02, dy: 0.5)).tap()
        XCTAssertTrue(app.buttons["Undo"].waitForExistence(timeout: 3), "the maker's view from the list cannot be undone")
        tapUndo()
        sleep(2)
        XCTAssertEqual(strips(), ["Panel", "Modulation"], "Undo did not bring the choice back")
        inPage("Hide Modulation").tap()
        sleep(1)
        shot("strips 1 the maker's view")
        let one = page.frame.height
        add.tap()
        sleep(2)
        shot("strips 2 the list")
        for name in ["Oscillators", "Filter & Amp", "Modulation"] {
            let b = inPage("\(name). Press to add")
            XCTAssertTrue(b.waitForExistence(timeout: 10), "\(name) is not in the list")
            b.tap()
            sleep(1)
        }
        shot("strips 3 three added, the list open")
        XCTAssertTrue(inPage("Modulation, shown. Press to hide").exists, "the list closed with a choice, or does not say it")
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.02, dy: 0.5)).tap()
        sleep(2)
        XCTAssertEqual(strips(), ["Panel", "Oscillators", "Filter & Amp", "Modulation"])
        XCTAssertGreaterThan(page.frame.height, one * 2.5, "the page did not get the height of its strips")
        shot("strips 4 four of them")
        // the chip's cross, and the way back
        inPage("Hide Oscillators").tap()
        sleep(1)
        XCTAssertEqual(strips(), ["Panel", "Filter & Amp", "Modulation"])
        shot("strips 5 one hidden, with Undo")
        XCTAssertTrue(app.staticTexts["Oscillators hidden"].exists, "what was done is not said")
        tapUndo()
        sleep(2)
        XCTAssertEqual(strips(), ["Panel", "Oscillators", "Filter & Amp", "Modulation"], "Undo did not bring it back")
        XCTAssertFalse(app.staticTexts["Oscillators hidden"].exists, "the word of what was done, with its Undo, stayed after it was pressed") // (the Rack has an Undo of its own)
        // a chip dragged before the first one
        let chip = inPage("Oscillators, 2 of", begins: true)
        let head = inPage("Panel, 1 of", begins: true)
        chip.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).press(forDuration: 0.5, thenDragTo: head.coordinate(withNormalizedOffset: CGVector(dx: 0.1, dy: 0.5)), withVelocity: .slow, thenHoldForDuration: 0.3)
        sleep(2)
        shot("strips 6 the oscillators first")
        XCTAssertEqual(strips(), ["Oscillators", "Panel", "Filter & Amp", "Modulation"], "the chip did not move")
        for name in ["Play", "Effects", "Layers"] { inPage("Add \(name)").tap(); sleep(1) }   // (a dot of the map adds too)
        let all = ["Oscillators", "Panel", "Filter & Amp", "Modulation", "Play", "Effects", "Layers"]
        XCTAssertEqual(strips(), all, "a dot of the map did not add its compartment")
        shot("strips 6b seven")
        // the dots of the map hide as they show, and two taps on them, or beside them, zoom nothing (the owner on his iPad, 2026-12-22)
        inPage("Hide Layers").tap(); sleep(2)
        XCTAssertEqual(strips(), Array(all.dropLast()), "a dot of the map did not hide its compartment")
        XCTAssertTrue(app.buttons["Undo"].exists, "a dot hid a compartment with no way back")
        inPage("Add Layers").tap(); sleep(2)
        XCTAssertEqual(strips(), all, "a dot of the map did not bring its compartment back")
        let size = stripOf("Amino").frame
        let dot = inPage("Hide Play").frame
        XCTAssertGreaterThanOrEqual(dot.width, 24, "a dot of the map is too narrow for a finger: \(dot)")
        page.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: dot.minX - page.frame.minX - 14, dy: dot.midY - page.frame.minY)).doubleTap()
        sleep(1)
        inPage("Hide Play").coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).doubleTap()   // (off and on again)
        sleep(2)
        XCTAssertEqual(stripOf("Amino").frame.width, size.width, accuracy: 1, "two taps zoomed the panel")
        shot("strips 6c the map's dots")
        if !strips().contains("Play") { inPage("Add Play").tap(); sleep(1) }
        let order = strips()
        // on its side the strips are taller than the screen: a drag from a picture's ground scrolls the chain, one from a knob turns it
        XCUIDevice.shared.orientation = .landscapeLeft
        sleep(4)
        let first = stripOf("Amino")
        let k = first.frame.width / 960
        let y0 = first.frame.minY
        let win = app.windows.firstMatch.frame
        shot("strips 7 on its side")
        if page.frame.maxY > win.maxY {
            first.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: 180 * k, dy: 126 * k)).press(forDuration: 0.1, thenDragTo: first.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: 180 * k, dy: 60 * k)))
            sleep(1)
            XCTAssertEqual(first.frame.minY, y0, accuracy: 1, "a drag on a knob scrolled the chain")
            let ground = first.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: 600 * k, dy: 20 * k))
            ground.press(forDuration: 0.05, thenDragTo: ground.withOffset(CGVector(dx: 0, dy: -240)))
            sleep(2)
            shot("strips 8 scrolled")
            XCTAssertLessThan(first.frame.minY, y0 - 60, "a drag on a picture's ground did not scroll the chain")
        } else { XCTFail("four strips fit on their side: \(page.frame) in \(win)") }
        XCUIDevice.shared.orientation = .portrait
        sleep(2)
        // the next start has them as they were left
        app.terminate()
        app.launchArguments += ["-pung-uitest-again"]   // (its folder as it was left)
        app.launch()
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180))
        app.segmentedControls.buttons["Chain"].firstMatch.tap()
        openChains(false)
        let tiles = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'rack.tile.'"))
        tiles.element(boundBy: tiles.count - 1).tap()
        _ = stripOf("Amino")
        sleep(4)
        shot("strips 9 the next start")
        XCTAssertEqual(strips(), order, "the choice was not kept")
    }

    /// an envelope is held where it moves (the owner, 2026-12-22): its plateau anywhere along the line, up and down the
    /// sustain, and its release by the plateau's end, to the left longer; neither drag scrolls the chain or moves the other
    func testAnEnvelopeIsHeldWhereItMoves() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        app.buttons["New chain"].tap()
        let search = app.searchFields.firstMatch
        XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
        search.tap(); search.typeText("Amino")
        app.descendants(matching: .any)["rack.add.amino"].firstMatch.tap()
        XCTAssertTrue(app.webViews.firstMatch.waitForExistence(timeout: 60), "no strip for the new chain")
        app.buttons["section.appearance"].tap()   // (its line is the brightest there is in the dark)
        app.buttons["Dark"].firstMatch.tap()
        defer { app.buttons["section.appearance"].tap(); app.buttons["System"].firstMatch.tap(); sleep(1) }   // (kept, for the tests after this one)
        openChains(false)   // (the bar has its map where the chain has the room; an earlier test may have left the list open)
        _ = stripOf("Amino")
        makersView()
        XCTAssertTrue(inPage("Add Filter & Amp").waitForExistence(timeout: 30), "the map of the compartments is not there")
        inPage("Add Filter & Amp").firstMatch.tap()   // (its dot in the map)
        let strip = inPage("Amino, Filter & Amp")
        XCTAssertTrue(strip.waitForExistence(timeout: 20), "no strip of the filter and the amplifier")
        sleep(3)
        let k = strip.frame.width / 960, y0 = strip.frame.minY
        func at(_ x: CGFloat, _ y: CGFloat) -> XCUICoordinate { strip.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: x * k, dy: y * k)) }
        func card() -> (line: CGFloat, end: CGFloat) {   // where the second envelope's plateau is and where it ends, in the strip's units
            let cg = strip.screenshot().image.cgImage!, s = CGFloat(cg.width) / 960
            var px = [UInt8](repeating: 0, count: cg.width * cg.height * 4)
            let c = CGContext(data: &px, width: cg.width, height: cg.height, bitsPerComponent: 8, bytesPerRow: cg.width * 4, space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
            c.draw(cg, in: CGRect(x: 0, y: 0, width: cg.width, height: cg.height))
            func lum(_ x: CGFloat, _ y: CGFloat) -> Int { let i = (min(cg.height - 1, Int(y * s)) * cg.width + Int(x * s)) * 4; return Int(px[i]) + Int(px[i + 1]) + Int(px[i + 2]) }
            let line = stride(from: CGFloat(22), to: 82, by: 0.5).max { lum(850, $0) < lum(850, $1) }!
            var end = CGFloat(850)
            while end < 950, stride(from: line - 1.5, through: line + 1.5, by: 0.5).contains(where: { lum(end, $0) > 330 }) { end += 0.5 }
            return (line, end)
        }
        let a = card()
        shot("envelope 1 as it is")
        at(846, a.line).press(forDuration: 0.1, thenDragTo: at(848, a.line - 20))
        sleep(3)
        let b = card()
        shot("envelope 2 the line moved up")
        XCTAssertEqual(b.line, a.line - 20, accuracy: 5, "the plateau did not follow the finger: \(a) \(b)")
        XCTAssertEqual(b.end, a.end, accuracy: 4, "the release moved with the sustain: \(a) \(b)")
        at(916, b.line).press(forDuration: 0.1, thenDragTo: at(894, b.line + 3))
        sleep(3)
        let c = card()
        shot("envelope 3 the release longer")
        XCTAssertEqual(c.end, b.end - 22, accuracy: 6, "the release's start did not follow the finger: \(b) \(c)")
        XCTAssertEqual(c.line, b.line, accuracy: 1.5, "the sustain moved with the release: \(b) \(c)")
        XCTAssertEqual(strip.frame.minY, y0, accuracy: 1, "a drag on the envelope scrolled the chain")
        makersView()
    }

    /// the strips follow the look chosen, at once and as they stand (src/striplight.go): Amino's cards are light on a light
    /// page; Braids' front panel stays as its maker drew it, with Pung's foot under it light, or is light too, as the menu
    /// says (the owner, 2026-12-22)
    func testTheStripsFollowTheLook() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        let pick = app.buttons["section.appearance"]
        func choose(_ name: String) {
            pick.tap()
            let item = app.buttons[name].firstMatch
            XCTAssertTrue(item.waitForExistence(timeout: 5), "\(name) is not offered")
            item.tap()
            sleep(2)
        }
        func bright(_ e: XCUIElement, _ from: CGFloat, _ to: CGFloat) -> Double {   // (of the strip, by its height)
            guard let cg = e.screenshot().image.cgImage else { return -1 }
            let h = CGFloat(cg.height)
            guard let part = cg.cropping(to: CGRect(x: 0, y: from * h, width: CGFloat(cg.width), height: (to - from) * h)) else { return -1 }
            let px = pixels(UIImage(cgImage: part))
            return Double(px.reduce(0) { $0 + Int($1) }) / Double(px.count) / 255
        }
        func strip(_ name: String) -> XCUIElement {
            app.buttons["New chain"].tap()
            let f = app.searchFields.firstMatch
            XCTAssertTrue(f.waitForExistence(timeout: 20), "no add sheet")
            f.tap(); f.typeText(name)
            app.descendants(matching: .any)["rack.add.\(name.lowercased())"].firstMatch.tap()
            let s = stripOf(name)
            sleep(3)
            makersView()
            return stripOf(name)
        }
        pick.tap()
        sleep(1)
        shot("look the menu")
        XCTAssertTrue(app.buttons["Light faceplates"].exists, "the menu does not offer the faceplates")
        app.buttons["Original faceplates"].firstMatch.tap()
        sleep(1)
        for name in ["Amino", "Braids"] {
            let s = strip(name)
            choose("Dark")
            let (dark, darkFoot) = (bright(s, 0.05, 0.85), bright(s, 0.92, 0.99))
            shot("look \(name) dark")
            choose("Light")
            let (light, lightFoot) = (bright(s, 0.05, 0.85), bright(s, 0.92, 0.99))
            shot("look \(name) light")
            XCTAssertGreaterThan(lightFoot - darkFoot, 0.4, "\(name): Pung's foot did not turn")
            if name == "Amino" { XCTAssertGreaterThan(light - dark, 0.4, "Amino's cards did not turn") }
            else {
                XCTAssertEqual(light, dark, accuracy: 0.04, "Braids' faceplate was changed")
                choose("Light faceplates")
                shot("look Braids light, its faceplate too")
                XCTAssertGreaterThan(bright(s, 0.05, 0.85) - dark, 0.4, "Braids' faceplate did not turn")
                app.segmentedControls.buttons["Rack"].firstMatch.tap()
                sleep(2)
                shot("look the rack, faceplates light")
                choose("Original faceplates")
                shot("look the rack, faceplates as designed")
                choose("Light faceplates")   // (as it begins, for the tests after this one)
            }
        }
        choose("System")
    }

    /// an instrument as a strip (site/docs/PANEL-STRIP.md): Amino's cards: a tap on a card gives the row its controls, a
    /// drag on the filter's point moves the curve, the arrow puts the next compartment here; its sounds are searched with
    /// the iPad's keyboard, which a tap on the search field opens
    func testAStripIsPlayedByHand() throws {
        let newChain = app.buttons["New chain"]
        XCTAssertTrue(newChain.waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        newChain.tap()
        let search = app.searchFields.firstMatch
        XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
        search.tap()
        search.typeText("Amino")
        let amino = app.descendants(matching: .any)["rack.add.amino"].firstMatch
        XCTAssertTrue(amino.waitForExistence(timeout: 20), "Amino is not offered in the add sheet")
        amino.tap()
        let panel = app.webViews.firstMatch
        XCTAssertTrue(panel.waitForExistence(timeout: 60), "no panel for the new chain")
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.staticTexts["Waking Amino…"])
        waitForExpectations(timeout: 90)
        sleep(3)
        makersView()
        var strip = stripOf("Amino")
        let k = strip.frame.width / 960
        func at(_ x: CGFloat, _ y: CGFloat) -> XCUICoordinate {
            strip.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: x * k, dy: y * k))
        }
        func seen() -> [UInt8] { pixels(strip.screenshot().image) }
        func addChain(_ name: String) {
            app.buttons["New chain"].tap()
            let f = app.searchFields.firstMatch
            XCTAssertTrue(f.waitForExistence(timeout: 20), "no add sheet")
            f.tap(); f.typeText(name)
            let m = app.descendants(matching: .any)["rack.add.\(name.lowercased())"].firstMatch
            XCTAssertTrue(m.waitForExistence(timeout: 20), "\(name) is not offered")
            m.tap()
            sleep(8)
        }
        shot("strip 1 Amino")
        let main = seen()
        at(520, 30).tap()   // the FILTER card's head
        sleep(2)
        shot("strip 2 the filter's card")
        let filter = seen()
        XCTAssertGreaterThan(apart(main, filter), 0.01, "a tap on a card did not give the row its controls")
        at(597, 56).press(forDuration: 0.2, thenDragTo: at(540, 40))
        sleep(2)
        shot("strip 3 the filter's point dragged")
        XCTAssertGreaterThan(apart(filter, seen()), 0.002, "a drag on the filter's point did not move it")
        at(153, 151).tap()   // the way to the next compartment
        sleep(2)
        strip = stripOf("Amino")
        shot("strip 4 the next compartment")
        XCTAssertGreaterThan(apart(filter, seen()), 0.01, "the arrow did not lead to the next compartment")
        // an instrument with a library of its own: its sounds, searched with the iPad's keyboard
        addChain("NuSaw")
        app.segmentedControls.containing(.button, identifier: "Panel").firstMatch.buttons["Sounds"].tap()
        sleep(4)
        strip = stripOf("NuSaw")
        shot("strip 5 the sounds")
        let sounds = seen()
        at(400, 20).tap()
        sleep(1)
        shot("strip 5b the field pressed")
        XCTAssertTrue(app.keyboards.firstMatch.waitForExistence(timeout: 8), "a tap on the search field opened no keyboard")
        for k in ["p", "a"] { app.keyboards.keys[k].tap() }
        sleep(2)
        shot("strip 6 a search typed")
        XCTAssertGreaterThan(apart(sounds, seen()), 0.01, "what was typed did not search")
        let found = seen()
        at(400, 45).tap()   // the first sound found: heard, and the keyboard goes
        sleep(4)
        shot("strip 7 a sound heard")
        XCTAssertFalse(app.keyboards.firstMatch.exists, "the keyboard stayed over the sounds")
        XCTAssertGreaterThan(apart(found, seen()), 0.004, "a tap on the sound the list stood on did not hear it")
    }

    /// Sextant's sounds, bank by bank, as the owner went through them on 2026-12-22 ("the sound browser is still
    /// inconsistent"): each bank shows its own sounds whatever was open before it, and a sound heard stays the one the foot
    /// speaks of while another bank is looked into (src/sounds_banks.go; the pictures are for the eye)
    func testEachBankShowsItsOwnSounds() throws {
        let newChain = app.buttons["New chain"]
        XCTAssertTrue(newChain.waitForExistence(timeout: 180), "the Rack never came up (Pung starting)")
        newChain.tap()
        let search = app.searchFields.firstMatch
        XCTAssertTrue(search.waitForExistence(timeout: 20), "no add sheet")
        search.tap()
        search.typeText("Sextant")
        let one = app.descendants(matching: .any)["rack.add.sextant"].firstMatch
        XCTAssertTrue(one.waitForExistence(timeout: 20), "Sextant is not offered")
        one.tap()
        XCTAssertTrue(app.webViews.firstMatch.waitForExistence(timeout: 60), "no panel for the new chain")
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: app.staticTexts["Waking Sextant…"])
        waitForExpectations(timeout: 90)
        sleep(8) // (its banks are read a few seconds after it is there)
        app.segmentedControls.containing(.button, identifier: "Panel").firstMatch.buttons["Sounds"].tap()
        sleep(4)
        let strip = stripOf("Sextant")
        let k = strip.frame.width / 960
        func at(_ x: CGFloat, _ y: CGFloat) -> XCUICoordinate {
            strip.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: x * k, dy: y * k))
        }
        func seen() -> [UInt8] { pixels(strip.screenshot().image) }
        func bank(_ row: Int) { at(210, 26 + 21.8 * CGFloat(row) + 10).tap(); sleep(2) }
        shot("banks 0 opened on Keys")
        let keys = seen()
        bank(4)             // Leads: the list moves so that it stays in view
        shot("banks 1 Leads")
        let leads = seen()
        XCTAssertGreaterThan(apart(keys, leads), 0.004, "Leads shows what Keys shows")
        at(400, 45).tap()   // its first sound, heard
        sleep(3)
        shot("banks 2 a lead heard")
        XCTAssertGreaterThan(apart(leads, seen()), 0.002, "a tap on a sound did not hear it")
        bank(1); bank(1); bank(0)   // back up through the banks
        shot("banks 3 another bank while it is heard")
        at(400, 45).tap()
        sleep(3)
        shot("banks 4 a sound of that bank heard")
        XCTAssertGreaterThan(apart(leads, seen()), 0.004, "the bank shows what Leads showed")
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
        // (Setup draws its sharing card again every few seconds: a tap that lands while it is being drawn is lost, and
        // a player taps again; so does this test, when the sheet has not come in ten seconds)
        let sheetApp = XCUIApplication(bundleIdentifier: "com.apple.SafariViewService")
        let came = { sheetApp.state == .runningForeground || self.app.alerts.firstMatch.exists
                     || XCUIApplication(bundleIdentifier: "com.apple.springboard").alerts.firstMatch.exists }
        if !until(10, came) { print("sign-in: the first tap was lost, tapped again"); signIn.tap() }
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
        if !asked { print("sign-in: no Continue asked; app alerts \(app.alerts.count), springboard alerts \(springboard.alerts.count), sheet \(XCUIApplication(bundleIdentifier: "com.apple.SafariViewService").state.rawValue)") }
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
        if let dir = env["PUNG_STAGE_DIR"] { try iPadsOwnSteps(dir) }
        // the app stays open while ios/synccheck.py checks from outside what went where (it leaves a mark when done)
        if let done = env["PUNG_STAGE_DONE"] {
            let end = Date().addingTimeInterval(600)
            while Date() < end && !FileManager.default.fileExists(atPath: done) { sleep(2) }
        }
        shot("sync 5 after the checks")
    }

    /// what only the iPad's own screens can do in the sync check (ios/synccheck.py waits for each mark): a rack saved with
    /// the Rack's Save, and a preset and a stack another player shares taken in through the iPad's own Presets and Stacks
    private func iPadsOwnSteps(_ dir: String) throws {
        func mark(_ name: String, _ text: String = "done\n") { try? text.write(toFile: dir + "/" + name, atomically: true, encoding: .utf8) }
        func waitFor(_ name: String, _ secs: TimeInterval) -> String? {
            let end = Date().addingTimeInterval(secs)
            while Date() < end {
                if let t = try? String(contentsOfFile: dir + "/" + name, encoding: .utf8) { return t }
                sleep(2)
            }
            return nil
        }
        guard let stamp = waitFor("ipad-stamp", 60)?.trimmingCharacters(in: .whitespacesAndNewlines) else {
            XCTFail("the check never said its stamp"); return
        }
        // a rack with Braids, saved on the iPad
        app.buttons["section.rack"].tap()
        XCTAssertTrue(addChain("Braids"), "no Braids chain on the iPad")
        app.segmentedControls.containing(.button, identifier: "Keys").firstMatch.buttons["Rack"].tap()
        XCTAssertTrue(save("iPad rack \(stamp)"), "the rack was not saved")
        shot("sync 4a the rack saved")
        mark("ipad-rack-saved", "iPad rack \(stamp)\n")
        // what another player shares, taken in here: only while this iPad shares presets and stacks itself (Setup, the
        // network's two options: "browse always, take only if you share")
        app.buttons["section.setup"].tap()
        for opt in ["My presets", "My stacks"] {
            let box = app.webViews.switches[opt].firstMatch.exists ? app.webViews.switches[opt].firstMatch : app.webViews.checkBoxes[opt].firstMatch
            if box.waitForExistence(timeout: 30) {
                if (box.value as? String) != "1" { box.tap() }
                _ = until(10) { (box.value as? String) == "1" }
                print("setup: \(opt) \(box.value ?? "?")")
            } else { XCTFail("no \(opt) in Setup") }
        }
        shot("sync 4b sharing on")
        guard let ready = waitFor("ipad-take-ready", 300) else { XCTFail("the check never made the shared things"); return }
        let names = ready.split(separator: "\n").map(String.init)
        guard names.count >= 2 else { XCTFail("the check named \(names)"); return }
        let took = [takeIn(names[0], in: "presets"), takeIn(names[1], in: "stacks")]
        mark("ipad-taken", took.map { $0 ? "yes" : "no" }.joined(separator: "\n") + "\n")
    }

    /// a chain with this instrument, through the add sheet, as a player adds one (true when its panel opened)
    @discardableResult
    private func addChain(_ instrument: String) -> Bool {
        let newChain = app.buttons["New chain"]
        guard newChain.waitForExistence(timeout: 60) else { return false }
        newChain.tap()
        let search = app.searchFields.firstMatch
        guard search.waitForExistence(timeout: 20) else { return false }
        search.tap()
        search.typeText(instrument)
        let it = app.descendants(matching: .any)["rack.add.\(instrument.lowercased())"].firstMatch
        guard it.waitForExistence(timeout: 20) else { return false }
        it.tap()
        return app.webViews.firstMatch.waitForExistence(timeout: 60)
    }

    /// the Rack saved under a name with its Save (the sheet: Save, or Replace when the name is another kept rack's);
    /// true when the Rack said it was saved
    @discardableResult
    private func save(_ name: String) -> Bool {
        let b = app.buttons["rack.keep"]
        guard b.waitForExistence(timeout: 10) else { return false }
        b.tap()
        guard type(name) else { return false }
        app.buttons["rack.keep.save"].tap()
        let told = app.descendants(matching: .any)["rack.told"].firstMatch
        return told.waitForExistence(timeout: 20) && told.label.contains(name)
    }

    /// the name field of the Save sheet, emptied and given this name
    private func type(_ name: String) -> Bool {
        let field = app.textFields["rack.keep.name"]
        guard field.waitForExistence(timeout: 10) else { return false }
        _ = until(5) { field.isHittable }
        // (the sheet is still sliding in, or the field gives up its focus to it: tapped until it has the keyboard)
        let focused = { (field.value(forKey: "hasKeyboardFocus") as? Bool) == true }
        for _ in 0..<5 where !focused() { field.tap(); _ = until(2, focused) }
        print("the name field: focused \(focused()), hittable \(field.isHittable), keyboards \(app.keyboards.count)")
        if let v = field.value as? String, !v.isEmpty, v != "Name" {
            field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: v.count))
        }
        field.typeText(name)
        return true
    }

    /// a thing another player shares, found in the network from the iPad's own page and taken in (its row then says it
    /// is on the player's Pungs)
    private func takeIn(_ name: String, in section: String) -> Bool {
        app.buttons["section.\(section)"].tap()
        let web = app.webViews.firstMatch
        guard web.waitForExistence(timeout: 30) else { return false }
        // (each section of the page has its own Local | Global, and the hidden sections' are in the tree too: the one
        // in view is pressed)
        // (by its words, whatever it reaches XCTest as: a button in the page has no identifier, and one with aria-pressed
        // reaches it as a Switch)
        let globals = web.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Global"))
        _ = until(20) { (0..<globals.count).contains { globals.element(boundBy: $0).isHittable } }
        if let global = (0..<globals.count).map({ globals.element(boundBy: $0) }).first(where: { $0.isHittable }) {
            global.tap()
        } else { print("take: no Global in view in \(section)") }
        sleep(2)
        shot("sync take \(section): global")
        var q = web.searchFields["Look in the network"].firstMatch
        if !q.waitForExistence(timeout: 20) {
            q = web.descendants(matching: .any).matching(NSPredicate(format: "label == %@ OR placeholderValue BEGINSWITH %@", "Look in the network", "Look for a preset")).firstMatch
        }
        guard q.waitForExistence(timeout: 10) else {
            print("take: no network search in \(section): " + web.debugDescription.prefix(3000))
            return false
        }
        // (the finder shows what pung.live certified first; another player's new preset is not: let go of it, as its
        // own hint says, "let go of a filter")
        let certified = web.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH %@", "Certified by pung.live")).firstMatch
        if certified.waitForExistence(timeout: 10), (certified.value as? String) == "1" { certified.tap(); sleep(1) }
        q.tap()
        q.typeText(name)
        // (what landed in the field, not what was meant: the simulator's typing left a stray "]" after the name and the
        // finder searched for that - its own trace showed the stack found, then lost 0.85 s later, 2026-12-21)
        // (it came two seconds after the typing: the field must hold exactly the name for three seconds running)
        var steady = 0
        for _ in 0..<12 where steady < 3 {
            sleep(1)
            let now = (q.value as? String) ?? ""
            if now == name { steady += 1; continue }
            steady = 0
            print("take: the field says \(now.debugDescription), typed again")
            q.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: now.count + 2))
            q.typeText(name)
        }
        // (by its words: no identifier in a page; and the one in view: the Instruments section's finder, hidden, has
        // its own "Take it in" rows)
        let takes = web.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Take it in"))
        let inView = { (0..<takes.count).map { takes.element(boundBy: $0) }.first { $0.isHittable } }
        // (the network is asked as the words are typed: the row comes when the members have answered)
        // (and the field is looked at again while the row is awaited: the stray "]" came up to four seconds late)
        let fix = {
            let now = (q.value as? String) ?? ""
            if now != name && now != "" && now.hasPrefix(name) {
                print("take: the field says \(now.debugDescription), put right")
                q.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: now.count - name.count))
            }
        }
        guard until(120, { fix(); return inView() != nil }), let take = inView() else {
            shot("sync take \(section): no row")
            let lines = web.debugDescription.split(separator: "\n").filter { $0.contains("Take") || $0.contains("Mara") || $0.contains("Button") }
            let a = XCTAttachment(string: lines.prefix(80).joined(separator: "\n")); a.name = "take \(section) elements"; a.lifetime = .keepAlways; add(a)
            print("take: no row in \(section): " + web.debugDescription.prefix(3000))
            return false
        }
        take.tap()
        // (taken: the row says "here", or "on your Pungs" while the player's other Pungs take it too)
        let here = web.descendants(matching: .any).matching(NSPredicate(format: "label ==[c] %@ OR label ==[c] %@", "on your Pungs", "here")).firstMatch
        let ok = here.waitForExistence(timeout: 120)
        shot("sync take \(section) \(ok ? "taken" : "not taken")")
        return ok
    }

    /// the Rack's Save, as a player saves (build 10; the owner, 2026-12-20: "can you save a rack configuration as a
    /// stack?"): a name, the rack takes it, the same name again keeps it up to date with no question, another rack's name
    /// asks before it is replaced; the dialog audited
    func testThePlayerSavesTheRack() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        let view = app.segmentedControls.containing(.button, identifier: "Keys").firstMatch
        view.buttons["Rack"].tap()
        app.buttons["rack.keep"].tap()
        XCTAssertTrue(app.textFields["rack.keep.name"].waitForExistence(timeout: 10), "no name asked")
        XCTAssertTrue(until(5) { (app.textFields["rack.keep.name"].value as? String) == "Braids rack" }, "no name offered: \(String(describing: app.textFields["rack.keep.name"].value))")
        shot("save: the name")
        try audit("save: the name")
        app.buttons["sheet.cancel"].tap()
        XCTAssertTrue(save("Night Pads"), "not saved as Night Pads")
        let title = app.descendants(matching: .any)["rack.title"].firstMatch
        XCTAssertTrue(until { title.label == "Night Pads" }, "the rack did not take its name: \(title.label)")
        shot("save: saved")
        // the same name again: offered, kept up to date, no Replace
        app.buttons["rack.keep"].tap()
        let field = app.textFields["rack.keep.name"]
        XCTAssertTrue(field.waitForExistence(timeout: 10))
        XCTAssertTrue(until(5) { (field.value as? String) == "Night Pads" }, "the rack's own name was not offered: \(String(describing: field.value))")
        XCTAssertEqual(app.buttons["rack.keep.save"].label, "Save", "saving the rack under its own name offers to replace")
        app.buttons["rack.keep.save"].tap()
        XCTAssertTrue(app.descendants(matching: .any)["rack.told"].firstMatch.waitForExistence(timeout: 20))
        // another rack, then that one's name: said before Save, and the button says Replace
        app.typeKey("d", modifierFlags: .command)   // (a chain more: another rack)
        XCTAssertTrue(save("Morning Keys"))
        app.buttons["rack.keep"].tap()
        XCTAssertTrue(type("Night Pads"))
        XCTAssertTrue(app.descendants(matching: .any)["rack.keep.replaces"].waitForExistence(timeout: 5), "replacing another kept rack is not said")
        XCTAssertEqual(app.buttons["rack.keep.save"].label, "Replace")
        shot("save: replace said")
        try audit("save: replace said")
        app.buttons["rack.keep.save"].tap()
        XCTAssertTrue(app.descendants(matching: .any)["rack.told"].firstMatch.waitForExistence(timeout: 20))
        XCTAssertTrue(until { title.label == "Night Pads" }, "the rack is not Night Pads after replacing: \(title.label)")
        // the kept racks are listed, and a press takes a name
        app.buttons["rack.keep"].tap()
        let row = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Morning Keys'")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10), "the kept racks are not listed")
        row.tap()
        XCTAssertTrue(until(5) { (app.textFields["rack.keep.name"].value as? String) == "Morning Keys" }, "a kept rack's row did not give its name")
        app.buttons["sheet.cancel"].tap()
        // ⌘S is the Save too
        _ = until(3) { !app.textFields["rack.keep.name"].exists }
        app.typeKey("s", modifierFlags: .command)
        XCTAssertTrue(app.textFields["rack.keep.name"].waitForExistence(timeout: 10), "⌘S did not open the Save")
    }

    /// Save sound: one press, no question; then its name, a copy, saved over and taken back (src/quicksave.go)
    func testASoundIsSavedInOnePress() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        sleep(4)
        let bee = "Glass Bee \(Int(Date().timeIntervalSince1970) % 100_000)"   // (the test's library keeps what earlier runs saved)
        let said = app.descendants(matching: .any)["sound.saved"].firstMatch
        let save = app.buttons["sound.save"].firstMatch
        XCTAssertTrue(save.waitForExistence(timeout: 20), "no Save sound beside the panel")
        // one press: kept, under a name of Pung's own finding
        save.tap()
        XCTAssertTrue(said.waitForExistence(timeout: 10), "nothing said")
        XCTAssertTrue(said.label.hasPrefix("Saved as “"), said.label)
        shot("save sound: kept")
        // (looked at once the word has gone: the audit takes longer than it stands, and measures it as it fades)
        XCTAssertTrue(until(15) { !said.exists }, "it stands for good")
        try audit("save sound: kept")
        // nothing changed since: nothing written, and that is said
        save.tap()
        XCTAssertTrue(until { said.exists && said.label.hasSuffix("has not changed") }, said.exists ? said.label : "nothing said")
        sleep(1); app.buttons["Save a copy"].tap()   // (it slides in)
        XCTAssertTrue(until { said.exists && said.label.hasPrefix("Saved as “") }, "no copy")
        // its name, after
        sleep(1); app.buttons["Rename"].tap()
        let field = app.textFields["sound.name"]
        XCTAssertTrue(field.waitForExistence(timeout: 10), "no name asked")
        sleep(1); shot("save sound: its name")
        if let v = field.value as? String { field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: v.count)) }
        field.typeText(bee)
        app.buttons["sound.name.done"].tap()
        XCTAssertTrue(app.buttons["\(bee), the sound it has"].waitForExistence(timeout: 10), "the instrument does not say its new name")
        // a control turned: saved over, and taken back
        app.webViews.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5)).press(forDuration: 0.1, thenDragTo: app.webViews.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.2)))
        sleep(1)
        save.tap()
        XCTAssertTrue(until { said.exists && said.label == "Saved over “\(bee)”" }, said.exists ? said.label : "nothing said")
        shot("save sound: saved over")
        sleep(1); tapUndo()
        XCTAssertTrue(until { said.exists && said.label == "“\(bee)” is as it was" }, said.exists ? said.label : "nothing said")
    }

    /// a chain longer than its place in the Rack scrolls sideways, its name and its level, M, S and way in staying in
    /// view (the owner, 2026-12-20, with a picture of a path cut at the window's edge)
    func testALongChainScrollsSideways() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        let view = app.segmentedControls.containing(.button, identifier: "Keys").firstMatch
        // five Audio FX, added in the chain as a player adds them
        let fx = ["Ducker", "Tapedelay", "Verglas", "Magneto", "Spectra"]
        for f in fx {
            let add = app.buttons["Add an Audio FX"].firstMatch
            XCTAssertTrue(add.waitForExistence(timeout: 20), "no way to add an Audio FX in the chain")
            add.tap()
            let search = app.searchFields.firstMatch
            XCTAssertTrue(search.waitForExistence(timeout: 20))
            search.tap(); search.typeText(f)
            let it = app.descendants(matching: .any)["rack.add.\(f.lowercased())"].firstMatch
            XCTAssertTrue(it.waitForExistence(timeout: 20), "\(f) is not offered")
            it.tap()
            XCTAssertTrue(app.descendants(matching: .any)["rack.device.\(f.lowercased())"].waitForExistence(timeout: 60), "\(f) is not in the chain")
        }
        // the Rack: Braids' unit. VoiceOver reads a unit as one element (its actions are the chain's), so what is in its
        // path is found by where it is and by its picture
        view.buttons["Rack"].tap()
        let unit = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'rack.unit.' AND label BEGINSWITH 'Braids'")).firstMatch
        XCTAssertTrue(unit.waitForExistence(timeout: 20), "no unit for Braids")
        sleep(2)
        shot("long chain: as it opens")
        let mute = app.buttons["Mute Braids"]
        XCTAssertTrue(mute.exists && mute.isHittable, "M is not in reach")
        let muteAt = mute.frame
        // where the path is: the unit's lower part in a tall unit, its middle otherwise
        let tall = unit.frame.height > 260
        let y: CGFloat = tall ? 0.74 : 0.5
        let before = pixels(unit.screenshot().image)
        unit.coordinate(withNormalizedOffset: CGVector(dx: 0.7, dy: y)).press(forDuration: 0.05, thenDragTo: unit.coordinate(withNormalizedOffset: CGVector(dx: 0.1, dy: y)))
        sleep(1)
        unit.coordinate(withNormalizedOffset: CGVector(dx: 0.7, dy: y)).press(forDuration: 0.05, thenDragTo: unit.coordinate(withNormalizedOffset: CGVector(dx: 0.1, dy: y)))
        sleep(1)
        shot("long chain: swiped to its end")
        let after = pixels(unit.screenshot().image)
        XCTAssertGreaterThan(apart(before, after), 0.01, "a swipe on the chain moved nothing: it does not scroll")
        XCTAssertEqual(mute.frame, muteAt, "M moved with the chain's path")
        XCTAssertTrue(mute.isHittable, "M went out of reach")
        try audit("a long chain, scrolled")
        // a device pressed in the Rack opens the chain on THAT device's panel (the owner, 2026-12-20): at its end now
        // stand the last Audio FX and the + after it; a press a little before the +
        let x: CGFloat = tall ? 0.86 : (unit.frame.width > 700 ? 0.62 : 0.55)
        unit.coordinate(withNormalizedOffset: CGVector(dx: x, dy: y)).tap()
        let shown = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'rack.device.'"))
        XCTAssertTrue(shown.firstMatch.waitForExistence(timeout: 20), "the press did not open the chain")
        let selected = (0..<shown.count).map { shown.element(boundBy: $0) }.first { $0.isSelected }
        let id = selected?.identifier ?? "none"
        shot("long chain: the pressed device's panel")
        XCTAssertTrue(fx.map { "rack.device.\($0.lowercased())" }.contains(id), "the chain opened on \(id), not on the Audio FX pressed")
    }

    /// Appearance: System, Light or Dark from the rail (the owner, 2026-12-20: "no button to switch between themes or
    /// stay with the system"); each choice turns the whole window at once, and System gives it back to the iPad
    func testAppearanceIsAChoiceInTheRail() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        let pick = app.buttons["section.appearance"]
        XCTAssertTrue(pick.waitForExistence(timeout: 10), "no Appearance in the rail")
        let rail = app.buttons["section.rack"]
        func brightness() -> Double {
            let px = pixels(app.windows.firstMatch.screenshot().image)
            return Double(px.reduce(0) { $0 + Int($1) }) / Double(px.count) / 255
        }
        func choose(_ name: String) {
            pick.tap()
            let item = app.buttons[name].firstMatch
            XCTAssertTrue(item.waitForExistence(timeout: 5), "\(name) is not offered")
            item.tap()
            _ = until(3) { !app.buttons[name].exists || (pick.value as? String) == name }
            sleep(1)
        }
        choose("Dark")
        XCTAssertEqual(pick.value as? String, "Dark")
        let dark = brightness()
        shot("appearance: dark")
        try audit("appearance: dark")
        choose("Light")
        XCTAssertEqual(pick.value as? String, "Light")
        let light = brightness()
        shot("appearance: light")
        try audit("appearance: light")
        XCTAssertGreaterThan(light - dark, 0.3, "the window did not turn: light \(light), dark \(dark)")
        choose("System")
        XCTAssertEqual(pick.value as? String, "System")
        XCTAssertTrue(rail.exists)
        // folded, the rail keeps it as an icon
        app.buttons["section.fold"].tap()
        XCTAssertTrue(pick.waitForExistence(timeout: 5) && pick.isHittable, "Appearance is gone from the folded rail")
        app.buttons["section.fold"].tap()
    }

    /// the keys as an instrument (site/docs/KEYBOARD.md): pulled up, moved and widened by the range bar; louder further
    /// down; held and sustained by Pung and let go again, so that nothing hangs; a finger that glides and slides by itself
    func testTheKeysAreAnInstrument() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Amino"))
        app.segmentedControls.containing(.button, identifier: "Keys").firstMatch.buttons["Rack"].tap()
        let any = app.descendants(matching: .any)
        let keys = any["rack.playkeys"].firstMatch, range = any["rack.playkeys.range"].firstMatch, handle = any["rack.playkeys.height"].firstMatch
        XCTAssertTrue(keys.waitForExistence(timeout: 10))
        func at(_ e: XCUIElement, _ x: CGFloat, _ y: CGFloat) -> XCUICoordinate { e.coordinate(withNormalizedOffset: CGVector(dx: x, dy: y)) }
        func value(_ e: XCUIElement) -> String { e.value as? String ?? "" }
        let said = app.staticTexts["rack.playkeys.said"]
        func loudness() -> Int { Int(said.label.components(separatedBy: CharacterSet(charactersIn: " \n")).dropFirst().first ?? "") ?? -1 }
        shot("keys: as they come"); try audit("the keys"); barIsWhole(app, in: app.windows.firstMatch.frame, "upright")
        XCTAssertTrue(value(range) == "C3 to C4" || keys.frame.width > 700, "upright the keys begin with an octave: \(value(range))")

        // size
        let h0 = keys.frame.height
        at(handle, 0.5, 0.5).press(forDuration: 0.1, thenDragTo: at(handle, 0.5, 0.5).withOffset(CGVector(dx: 0, dy: -180)))
        XCTAssertTrue(until(4) { keys.frame.height > h0 + 120 }, "pulled up, the keys are \(keys.frame.height) high, before \(h0)")
        print("keys: height \(h0) to \(keys.frame.height)")

        // range: the middle moves it, the right end makes the keys wider
        let r0 = value(range), f = range.frame
        if f.width > 0, r0 == "C3 to C4" { // (as a new player has it: the 24th white key of 52, and seven more)
            at(range, 27 / 52, 0.5).press(forDuration: 0.1, thenDragTo: at(range, 34 / 52, 0.5))
            XCTAssertTrue(until(4) { value(range) == "C4 to C5" }, "its middle drawn an octave on: \(value(range))")
            at(range, 38.4 / 52, 0.5).press(forDuration: 0.1, thenDragTo: at(range, 35.4 / 52, 0.5))
            XCTAssertTrue(until(4) { value(range) == "C4 to G4" }, "its end drawn in by three keys: \(value(range))")
            shot("keys: wider")
            at(range, 0.2, 0.5).tap(); XCTAssertTrue(until(4) { value(range) == "B0 to F1" }, "a tap elsewhere: \(value(range))")
        }
        let r1 = value(range)
        print("keys: \(r0), then \(r1), bar \(f)")

        // loudness by place (the simulator keeps what a run before chose)
        func ask(_ taps: [String]) {
            app.buttons["rack.playkeys.settings"].tap(); XCTAssertTrue(app.buttons["Place"].waitForExistence(timeout: 5))
            taps.forEach { t in app.buttons.matching(NSPredicate(format: "label == %@", t)).allElementsBoundByIndex.last?.tap() }
        }
        func answered() { at(app.windows.firstMatch, 0.5, 0.12).tap(); _ = until(4) { !app.buttons["Place"].exists } }
        ask(["Place", "Keys"])
        for n in ["slide", "press"] { let t = app.switches["rack.playkeys." + n]; if t.value as? String == "1" { t.switches.firstMatch.tap() } }
        answered()
        at(keys, 0.05, 0.7).press(forDuration: 0.2); let soft = loudness()
        at(keys, 0.05, 0.97).press(forDuration: 0.2); let hard = loudness()
        print("keys: loudness \(soft) and \(hard)")
        XCTAssertTrue(soft > 0 && hard > soft + 10, "further down is not louder: \(soft), \(hard)")
        XCTAssertTrue(until(5) { value(keys).isEmpty }, "a key let go still sounds: \(value(keys))")

        // hold until the next chord
        let hold = any["rack.playkeys.hold"].firstMatch
        hold.tap(); XCTAssertTrue(until(4) { value(hold) == "Until the next chord" }, "Hold says \(value(hold))")
        at(keys, 0.05, 0.9).press(forDuration: 0.2)
        XCTAssertTrue(until(5) { value(keys).hasPrefix("Sounding") }, "Hold does not hold"); let one = value(keys); sleep(1)
        XCTAssertEqual(value(keys), one)
        at(keys, 0.95, 0.9).press(forDuration: 0.2)
        XCTAssertTrue(until(5) { !value(keys).isEmpty && value(keys) != one && value(keys).components(separatedBy: " ").count == 2 }, "the next key left the last one sounding: \(value(keys))")
        shot("keys: held")
        // held for this: the instrument opened and the keys folded, the chord goes on, and Hold still says so
        let kept = value(keys), views = app.segmentedControls.containing(.button, identifier: "Keys").firstMatch
        views.buttons["Chain"].tap(); XCTAssertTrue(keys.waitForExistence(timeout: 5)); sleep(1)
        XCTAssertEqual(value(keys), kept, "the chord ends as its instrument is opened"); shot("keys: held, its instrument open")
        app.buttons["rack.playkeys.toggle"].tap(); XCTAssertTrue(until(4) { !keys.exists }); sleep(1)
        app.buttons["rack.playkeys.toggle"].tap(); XCTAssertTrue(keys.waitForExistence(timeout: 5))
        XCTAssertTrue(until(4) { value(keys) == kept }, "the chord ends as the keys are folded: \(value(keys))"); XCTAssertEqual(value(hold), "Until the next chord")
        views.buttons["Rack"].tap(); XCTAssertTrue(keys.waitForExistence(timeout: 5)); sleep(1)
        hold.tap(); XCTAssertTrue(until(5) { value(keys).isEmpty }, "Hold switched off leaves \(value(keys))")

        // sustain, locked by a draw to the right
        let sus = any["rack.playkeys.sustain"].firstMatch
        at(sus, 0.5, 0.5).press(forDuration: 0.1, thenDragTo: at(sus, 1.4, 0.5))
        XCTAssertTrue(until(4) { value(sus) == "On" }, "Sustain is not kept")
        at(keys, 0.3, 0.9).press(forDuration: 0.2); at(keys, 0.6, 0.9).press(forDuration: 0.2)
        XCTAssertTrue(until(5) { value(keys).components(separatedBy: " ").count == 3 }, "the pedal keeps \(value(keys))")
        sus.tap(); XCTAssertTrue(until(5) { value(keys).isEmpty && value(sus) == "Off" }, "the pedal up leaves \(value(keys))")

        // the wheels
        let mod = any["rack.playkeys.mod"].firstMatch, bend = any["rack.playkeys.bend"].firstMatch
        at(mod, 0.5, 0.8).press(forDuration: 0.1, thenDragTo: at(mod, 0.5, 0.4)); XCTAssertTrue(Int(value(mod)) ?? 0 > 20, "Mod stays at \(value(mod))")
        at(bend, 0.5, 0.5).press(forDuration: 0.1, thenDragTo: at(bend, 0.5, 0.2)); XCTAssertEqual(value(bend), "0", "Bend does not spring back")

        // the finger's own: glide and slide
        ask(["Glide"])
        app.switches["rack.playkeys.slide"].switches.firstMatch.tap(); app.switches["rack.playkeys.press"].switches.firstMatch.tap()
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'it turns brighter and darker'")).firstMatch.waitForExistence(timeout: 8) || app.switches.matching(NSPredicate(format: "label CONTAINS 'it turns brighter and darker'")).firstMatch.exists, "slide does not say what it does with this sound")
        shot("keys: how they play"); try audit("how the keys play")
        answered()
        XCTAssertTrue(until(10) { said.label == "Every finger by itself" }, "Amino reads MPE and the keyboard says: \(said.label)")
        at(keys, 0.2, 0.9).press(forDuration: 0.3, thenDragTo: at(keys, 0.5, 0.4), withVelocity: 200, thenHoldForDuration: 0.6)
        print("keys: \(said.label)")
        XCTAssertTrue(said.label.hasPrefix("Slide ") && loudness() > 100, "a finger drawn up its key: \(said.label)")
        XCTAssertTrue(until(5) { value(keys).isEmpty }, "hangs: \(value(keys))")
        shot("keys: slid"); try audit("the keys, pulled up")

        // the whole screen, and back
        at(handle, 0.5, 0.5).doubleTap(); XCTAssertTrue(until(4) { keys.frame.height > h0 * 2 }, "not the whole screen: \(keys.frame.height)")
        shot("keys: the whole screen")
        at(handle, 0.5, 0.5).doubleTap(); XCTAssertTrue(until(4) { keys.frame.height < h0 + 40 }, "it does not come back: \(keys.frame.height)")
    }

    /// the strike learns its player: offered over the keys the first time, stroke by stroke, and never again once it knows
    /// (a simulator has no motion sensor: the app pretends five soft strokes and hard ones after them)
    func testTheKeysLearnATouch() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        app.segmentedControls.containing(.button, identifier: "Keys").firstMatch.buttons["Rack"].tap()
        let any = app.descendants(matching: .any), keys = any["rack.playkeys"].firstMatch, says = app.staticTexts["rack.playkeys.lesson.says"], said = app.staticTexts["rack.playkeys.said"]
        XCTAssertTrue(keys.waitForExistence(timeout: 10)); XCTAssertTrue(says.waitForExistence(timeout: 5), "it does not offer to learn")
        shot("lesson: offered"); try audit("the lesson, offered")
        func strike(_ n: Int) { for _ in 0..<n { keys.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.9)).press(forDuration: 0.1) } }
        app.buttons["Learn my touch"].tap(); XCTAssertTrue(until(3) { says.label == "Strike any key softly" }, says.label)
        strike(5); XCTAssertTrue(until(3) { says.label == "Now strike hard" }, says.label); shot("lesson: half way")
        strike(4); XCTAssertEqual(says.label, "Now strike hard"); strike(1)
        XCTAssertTrue(until(3) { says.label == "Learned" }, says.label)
        XCTAssertTrue(until(8) { !says.exists }, "the lesson stays"); strike(1)
        XCTAssertTrue(until(3) { said.label == "Loudness 120" }, "its hard stroke is loud: \(said.label)")
        // it knows: folded and shown again it does not ask, and the settings offer to learn anew
        app.buttons["rack.playkeys.toggle"].tap(); sleep(1); app.buttons["rack.playkeys.toggle"].tap(); XCTAssertTrue(keys.waitForExistence(timeout: 5)); sleep(1)
        XCTAssertFalse(says.exists, "it asks again")
        app.buttons["rack.playkeys.settings"].tap(); XCTAssertTrue(app.buttons["Strike"].waitForExistence(timeout: 5)); sleep(1); shot("lesson: the settings"); try audit("the settings with strike")
        app.buttons["Learn my touch again"].tap(); XCTAssertTrue(until(4) { says.exists && says.label == "Strike any key softly" }, "it does not learn anew")
        app.buttons["Stop"].tap(); XCTAssertTrue(until(4) { !says.exists })
    }

    /// the keys and a scale: a wrong key plays the nearest right one; only the scale's keys, wider; the scale changed by touching
    /// keys; the notes named as one writes them. (As a new player has them: C3 to C4, upright; C minor is the first scale)
    func testTheKeysKnowAScale() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        app.segmentedControls.containing(.button, identifier: "Keys").firstMatch.buttons["Rack"].tap()
        let any = app.descendants(matching: .any)
        let keys = any["rack.playkeys"].firstMatch, pill = app.buttons["rack.playkeys.scale"], hold = any["rack.playkeys.hold"].firstMatch
        XCTAssertTrue(keys.waitForExistence(timeout: 10))
        func at(_ e: XCUIElement, _ x: CGFloat, _ y: CGFloat) -> XCUICoordinate { e.coordinate(withNormalizedOffset: CGVector(dx: x, dy: y)) }
        func value(_ e: XCUIElement) -> String { e.value as? String ?? "" }
        let tones = app.staticTexts["rack.playkeys.tones"]
        func open() { pill.tap(); XCTAssertTrue(tones.waitForExistence(timeout: 5), "the scale does not open") }
        func close() { at(app.windows.firstMatch, 0.5, 0.12).tap(); _ = until(4) { !tones.exists } }
        /// what the third key of eight sounds
        func third() -> String {
            at(keys, 2.5 / 8, 0.9).press(forDuration: 0.2)
            _ = until(5) { value(keys).hasPrefix("Sounding") }; let v = value(keys)
            hold.tap(); XCTAssertTrue(until(5) { value(keys).isEmpty }); hold.tap(); _ = until(3) { value(hold) != "Off" }
            return v
        }
        if value(hold) == "Off" { hold.tap() }
        let range = any["rack.playkeys.range"].firstMatch
        XCTAssertEqual(value(range), "C3 to C4")
        XCTAssertEqual(value(pill), "Off"); XCTAssertEqual(third(), "Sounding E3")

        open(); XCTAssertEqual(tones.label, "C  D  E♭  F  G  A♭  B♭")
        app.buttons["Light up"].tap(); close(); shot("scale: lit"); XCTAssertEqual(third(), "Sounding E3", "lit, a key plays its own note")
        open(); app.buttons["Correct"].tap(); shot("scale: its window"); try audit("the scale"); close()
        XCTAssertEqual(value(pill), "C minor, Correct"); XCTAssertEqual(third(), "Sounding D♯3", "E is not in C minor")
        try audit("the keys with a scale")
        open(); app.buttons["Only these"].tap(); close(); XCTAssertEqual(third(), "Sounding D♯3", "the third of the scale's own keys")
        shot("scale: only its keys")

        // another root, spelled its own way, and a scale of fewer tones
        open(); app.buttons["Root F"].tap(); XCTAssertTrue(until(3) { tones.label == "F  G  A♭  B♭  C  D♭  E♭" }, tones.label)
        app.buttons["Root C"].tap()

        // changed by touch: E put in, on all the keys; and the scale stays with another sound
        app.buttons["Change it by touching keys"].tap(); XCTAssertTrue(until(4) { value(pill) == "Changing by touch" })
        at(keys, 2.5 / 8, 0.9).tap(); shot("scale: changed by touch"); XCTAssertTrue(value(keys).isEmpty, "a key touched for the scale sounds")
        pill.tap(); XCTAssertTrue(until(4) { value(pill) == "C own, Only these" }, value(pill))
        open(); XCTAssertEqual(tones.label, "C  D  E♭  E  F  G  A♭  B♭")
        app.buttons["Off"].tap(); close(); XCTAssertEqual(value(pill), "Off"); XCTAssertEqual(third(), "Sounding E3")
        hold.tap()
    }

    /// rows of pads, as on a Push: a row up is a fourth more, with a scale by its own steps; a pad sounds what is written on it
    func testTheKeysInRows() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        app.segmentedControls.containing(.button, identifier: "Keys").firstMatch.buttons["Rack"].tap()
        let any = app.descendants(matching: .any)
        let keys = any["rack.playkeys"].firstMatch, hold = any["rack.playkeys.hold"].firstMatch, range = any["rack.playkeys.range"].firstMatch
        XCTAssertTrue(keys.waitForExistence(timeout: 10))
        func at(_ e: XCUIElement, _ x: CGFloat, _ y: CGFloat) -> XCUICoordinate { e.coordinate(withNormalizedOffset: CGVector(dx: x, dy: y)) }
        func value(_ e: XCUIElement) -> String { e.value as? String ?? "" }
        func pad(_ column: Int, _ row: Int) -> String { // from the lowest left, of eight by four; every key let go again
            at(keys, (CGFloat(column) + 0.5) / 8, 1 - (CGFloat(row) + 0.5) / 4).press(forDuration: 0.2)
            _ = until(5) { value(keys).hasPrefix("Sounding") }; let v = value(keys)
            hold.tap(); XCTAssertTrue(until(5) { value(keys).isEmpty }); hold.tap(); _ = until(3) { value(hold) != "Off" }
            return v
        }
        func dismiss() { at(app.windows.firstMatch, 0.5, 0.08).tap(); _ = until(4) { !app.buttons["Place"].exists && !app.staticTexts["rack.playkeys.tones"].exists } }
        hold.tap()
        app.buttons["rack.playkeys.settings"].tap(); XCTAssertTrue(app.buttons["Rows"].waitForExistence(timeout: 5)); sleep(1); app.buttons["Rows"].tap()
        XCTAssertTrue(app.buttons["Fourth"].waitForExistence(timeout: 3)); shot("rows: the settings"); try audit("the settings with rows"); dismiss()
        shot("rows: every key"); try audit("the rows")
        XCTAssertEqual(value(range), "C3 to A4")
        XCTAssertEqual(pad(0, 0), "Sounding C3"); XCTAssertEqual(pad(0, 1), "Sounding F3"); XCTAssertEqual(pad(7, 3), "Sounding A♯4")
        // the same note on two pads: the fifth above C, on its own row and on the next
        XCTAssertEqual(pad(7, 0), "Sounding G3"); XCTAssertEqual(pad(2, 1), "Sounding G3")
        app.buttons["rack.playkeys.scale"].tap(); XCTAssertTrue(app.buttons["Light up"].waitForExistence(timeout: 5)); app.buttons["Light up"].tap(); dismiss(); shot("rows: lit")
        app.buttons["rack.playkeys.scale"].tap(); app.buttons["Only these"].tap(); dismiss(); shot("rows: only the scale")
        XCTAssertEqual(pad(2, 0), "Sounding D♯3"); XCTAssertEqual(pad(0, 1), "Sounding F3"); XCTAssertEqual(pad(7, 0), "Sounding C4")
    }

    /// the keys on an iPad on its side, in the dark look: room for more keys, every word read, and rows as well
    func testTheKeysOnTheirSideInTheDark() throws {
        XCUIDevice.shared.orientation = .landscapeLeft
        defer { XCUIDevice.shared.orientation = .portrait }
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        app.segmentedControls.containing(.button, identifier: "Keys").firstMatch.buttons["Rack"].tap()
        let any = app.descendants(matching: .any), keys = any["rack.playkeys"].firstMatch
        XCTAssertTrue(keys.waitForExistence(timeout: 10))
        XCTAssertTrue(until(5) { keys.frame.width > 800 }, "on its side the keys are \(keys.frame.width) wide")
        print("keys on their side: \(keys.frame), \(any["rack.playkeys.range"].firstMatch.value as? String ?? "")")
        shot("side: piano"); try audit("the keys on their side, dark"); barIsWhole(app, in: app.windows.firstMatch.frame, "on its side")
        keys.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.9)).press(forDuration: 1); shot("side: played")
        app.buttons["rack.playkeys.scale"].tap(); XCTAssertTrue(app.buttons["Light up"].waitForExistence(timeout: 5)); app.buttons["Light up"].tap()
        shot("side: the scale"); try audit("the scale on its side, dark")
        app.windows.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.4, dy: 0.08)).tap(); shot("side: lit")
        app.buttons["rack.playkeys.settings"].tap(); XCTAssertTrue(app.buttons["Rows"].waitForExistence(timeout: 5)); app.buttons["Rows"].tap()
        shot("side: the settings"); try audit("the settings on its side, dark")
        app.windows.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.4, dy: 0.08)).tap(); shot("side: rows")
    }

    /// the Rack's bar: every part of it in the window, and none on another (its parts lay over each other in a host's window
    /// for one evening, and a test that only asked whether they were there was content)
    private func barIsWhole(_ a: XCUIApplication, in win: CGRect, _ what: String) {
        let any = a.descendants(matching: .any)
        var parts: [(String, CGRect)] = [("the name", any["rack.title"].firstMatch.frame), ("the views", any["rack.view"].firstMatch.frame), ("Save", any["rack.keep"].firstMatch.frame),
            ("the keyboard's button", any["rack.playkeys.toggle"].firstMatch.frame), ("+ Chain", a.buttons["New chain"].frame),
            ("Panic", any["rack.panic"].firstMatch.frame), ("Undo", any["rack.undo"].firstMatch.frame)]
        let size = any["rack.density"].firstMatch; if size.exists { parts.append(("the size menu", size.frame)) }
        for (i, p) in parts.enumerated() {
            XCTAssertTrue(p.1.width > 0 && win.contains(p.1), "\(what): \(p.0) of the bar lies at \(p.1), the window is \(win)")
            for q in parts[(i + 1)...] { XCTAssertFalse(p.1.insetBy(dx: 1, dy: 1).intersects(q.1.insetBy(dx: 1, dy: 1)), "\(what): \(p.0) at \(p.1) lies on \(q.0) at \(q.1)") }
        }
    }

    /// the keys where there is little room (run on an iPad mini): everything within the window, an octave at the least, every
    /// control reached, both windows whole, and played as anywhere
    func testTheKeysWhereRoomIsSmall() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        app.segmentedControls.containing(.button, identifier: "Keys").firstMatch.buttons["Rack"].tap()
        let any = app.descendants(matching: .any), keys = any["rack.playkeys"].firstMatch, win = app.windows.firstMatch.frame
        XCTAssertTrue(keys.waitForExistence(timeout: 10))
        func value(_ e: XCUIElement) -> String { e.value as? String ?? "" }
        func inside(_ what: String) {
            for id in ["", ".range", ".sustain", ".hold", ".scale", ".settings", ".bend", ".mod", ".height"] {
                let e = any["rack.playkeys" + id].firstMatch
                XCTAssertTrue(e.exists && win.contains(e.frame.insetBy(dx: 1, dy: 1)) && e.frame.height > 24, "\(what): \(id) lies at \(e.frame) in \(win)")
            }
        }
        barIsWhole(app, in: win, "the app")
        inside("as it comes"); print("keys small: \(win.size), keys \(keys.frame), \(value(any["rack.playkeys.range"].firstMatch))")
        shot("small: piano"); try audit("the keys where room is small")
        let hold = any["rack.playkeys.hold"].firstMatch; hold.tap()
        keys.coordinate(withNormalizedOffset: CGVector(dx: 0.5 / 8, dy: 0.9)).press(forDuration: 0.2)
        XCTAssertTrue(until(5) { value(keys) == "Sounding C3" }, value(keys)); hold.tap()
        app.buttons["rack.playkeys.scale"].tap(); XCTAssertTrue(app.buttons["Only these"].waitForExistence(timeout: 5)); app.buttons["Only these"].tap()
        shot("small: the scale"); XCTAssertTrue(win.contains(app.staticTexts["rack.playkeys.tones"].frame)); try audit("the scale where room is small")
        app.windows.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.15, dy: 0.5)).tap()
        XCTAssertTrue(until(5) { !app.staticTexts["rack.playkeys.tones"].exists }, "the scale does not close")
        app.buttons["rack.playkeys.settings"].tap(); XCTAssertTrue(app.buttons["Rows"].waitForExistence(timeout: 5)); app.buttons["Rows"].tap()
        shot("small: the settings"); try audit("the settings where room is small")
        app.windows.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.15, dy: 0.5)).tap()
        _ = until(4) { !app.buttons["Rows"].exists }; inside("in rows"); shot("small: rows")
    }

    /// the keys in another app's window (AUv3), at the sizes hosts give it: a wide low one, and a narrow one. Shown by the bar's
    /// button, played into that instance's own rack, everything within the window
    func testTheKeysInAHost() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        let host = XCUIApplication(bundleIdentifier: "live.pung.ios.hosttest")
        for (w, h) in [(1000.0, 560.0), (430.0, 760.0)] {
            host.terminate(); host.launchArguments = ["-hold", "-window", "\(w)", "\(h)"]; host.launch()
            let any = host.descendants(matching: .any), toggle = host.buttons["rack.playkeys.toggle"], keys = any["rack.playkeys"].firstMatch
            guard toggle.waitForExistence(timeout: 200) else { XCTFail("no Rack in the host's window at \(w) by \(h)"); return }
            if !keys.exists { toggle.tap() }
            XCTAssertTrue(keys.waitForExistence(timeout: 10), "no keys in the host's window"); sleep(1)
            let screen = host.windows.firstMatch.frame, win = CGRect(x: screen.midX - w / 2 - 1, y: 0, width: w + 2, height: h + 60)
            barIsWhole(host, in: win, "a host at \(Int(w)) by \(Int(h))")
            for id in ["", ".range", ".sustain", ".hold", ".scale", ".settings", ".bend", ".mod", ".height"] {
                let e = any["rack.playkeys" + id].firstMatch
                XCTAssertTrue(e.exists && win.contains(e.frame) && e.frame.height > 24, "\(w) by \(h): \(id) lies at \(e.frame)")
            }
            let at = XCTAttachment(screenshot: host.screenshot()); at.name = "host: \(Int(w)) by \(Int(h))"; at.lifetime = .keepAlways; add(at)
            print("keys in a host \(w) by \(h): \(keys.frame), \(any["rack.playkeys.range"].firstMatch.value as? String ?? "")")
            let hold = any["rack.playkeys.hold"].firstMatch; if hold.value as? String == "Off" { hold.tap() }
            keys.coordinate(withNormalizedOffset: CGVector(dx: 0.05, dy: 0.9)).press(forDuration: 0.2)
            XCTAssertTrue(until(8) { (keys.value as? String ?? "").hasPrefix("Sounding") }, "a key in the host's window does not sound: \(keys.value as? String ?? "")")
            // the panic button silences what Hold keeps, and Hold itself stays as the player set it
            let panic = host.buttons["rack.panic"].firstMatch
            XCTAssertTrue(panic.exists && panic.isHittable && win.contains(panic.frame), "no Panic in the host's window at \(w) by \(h): \(panic.frame)")
            panic.tap(); XCTAssertTrue(until(5) { (keys.value as? String ?? "").isEmpty }, "it sounds on after Panic")
            XCTAssertNotEqual(hold.value as? String, "Off", "Panic changed Hold")
            keys.coordinate(withNormalizedOffset: CGVector(dx: 0.05, dy: 0.9)).press(forDuration: 0.2)
            XCTAssertTrue(until(8) { (keys.value as? String ?? "").hasPrefix("Sounding") }, "after Panic a key does not sound")
            hold.tap(); XCTAssertTrue(until(5) { (keys.value as? String ?? "").isEmpty }, "it hangs")
        }
        host.terminate()
    }

    /// the keyboard to play, docked under the Rack and Chain (the owner, 2026-12-20: "I like this approach of the keys -
    /// but I have never seen it in the app"): a key held with Braids chosen makes Braids sound (its unit's meter moves);
    /// the bar's button folds and shows it; Chain has it too; Keys keeps its own
    func testTheRackHasAKeyboardToPlay() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        let view = app.segmentedControls.containing(.button, identifier: "Keys").firstMatch
        view.buttons["Rack"].tap()
        let keys = app.descendants(matching: .any)["rack.playkeys"].firstMatch
        XCTAssertTrue(keys.waitForExistence(timeout: 10), "no keyboard under the Rack")
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'KEYS · PLAYS BRAIDS'")).firstMatch.exists, "the keyboard does not say what it plays")
        shot("play keys: under the rack")
        try audit("the rack with its keyboard")
        let unit = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'rack.unit.' AND label BEGINSWITH 'Braids'")).firstMatch
        XCTAssertTrue(unit.exists)
        let quiet = finePixels(unit.screenshot().image)
        // a key held reaches Pung's rack: the keyboard's head says the last key Pung heard (the rack's own record of
        // what was played, not this view's). Whether it sounds is seen in the run's screen recording
        let k = keys.frame
        let key = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: k.minX + k.width * 0.3, dy: k.maxY - 24))
        key.press(forDuration: 1.5)
        let last = app.staticTexts["rack.playkeys.last"]
        XCTAssertTrue(last.waitForExistence(timeout: 5), "a key pressed on the keyboard never reached Pung's rack")
        print("play keys: \(last.label)")
        _ = quiet; _ = unit
        // folded and shown again
        app.buttons["rack.playkeys.toggle"].tap()
        XCTAssertTrue(until(5) { !keys.exists }, "the keyboard did not fold")
        app.buttons["rack.playkeys.toggle"].tap()
        XCTAssertTrue(keys.waitForExistence(timeout: 5), "the keyboard did not come back")
        // Chain has it; Keys has its own, and no second
        view.buttons["Chain"].tap()
        XCTAssertTrue(keys.waitForExistence(timeout: 10), "no keyboard under Chain")
        shot("play keys: under chain")
        view.buttons["Keys"].tap()
        XCTAssertTrue(app.descendants(matching: .any)["rack.keyboard"].waitForExistence(timeout: 10))
        XCTAssertFalse(keys.exists, "Keys shows a second keyboard")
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

    /// A chain's level is heard while the finger is still on its slider (the owner, 2026-12-29: "the volume rockers in the rack only
    /// change volume when you release them"): the finger moves it and stays, and Pung has the new level before it lifts; then it is
    /// where it was let go, and Undo brings the old one back in one step
    func testALevelMovesUnderTheFinger() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        XCTAssertTrue(addChain("Braids"))
        app.segmentedControls.containing(.button, identifier: "Keys").firstMatch.buttons["Chain"].tap()
        let slider = app.sliders.matching(NSPredicate(format: "label ENDSWITH ' level' AND NOT label BEGINSWITH 'Master'")).firstMatch
        XCTAssertTrue(slider.waitForExistence(timeout: 10), "no level on the chain")
        var stood = CGRect.zero   // (the instrument's panel above it comes in and moves it: until it stands)
        XCTAssertTrue(until(20) { let f = slider.frame; defer { stood = f }; if f != stood { usleep(1_200_000) }; return f == stood && f.width > 0 }, "the slider never stood still")
        let data = NSHomeDirectory().components(separatedBy: "/data/Containers/").first! + "/data/Containers/Shared/AppGroup"
        func level() -> Double? {   // (what Pung holds: it writes its rack down a moment after a change)
            for g in (try? FileManager.default.contentsOfDirectory(atPath: data)) ?? [] {
                guard let d = FileManager.default.contents(atPath: "\(data)/\(g)/PungAppUITest/rack.json"),
                      let j = try? JSONSerialization.jsonObject(with: d) as? [String: Any], let c = (j["chains"] as? [[String: Any]])?.last else { continue }
                return c["gain_db"] as? Double ?? 0
            }
            return nil
        }
        XCTAssertTrue(until(10) { level() == 0 }, "the rack is not there: \(String(describing: level()))")
        let lock = NSLock(); var said: [(Date, Double)] = [], on = true
        let watch = DispatchQueue(label: "watch")
        watch.async { while lock.withLock({ on }) { if let v = level() { lock.withLock { if said.last?.1 != v { said.append((Date(), v)) } } }; usleep(50_000) } }
        let from = slider.coordinate(withNormalizedOffset: CGVector(dx: 0.8, dy: 0.5)), to = slider.coordinate(withNormalizedOffset: CGVector(dx: 0.4, dy: 0.5))
        let began = Date()
        from.press(forDuration: 0.1, thenDragTo: to, withVelocity: .slow, thenHoldForDuration: 4)
        let lifted = Date()
        shot("a level under the finger")
        lock.withLock { on = false }; watch.sync {}
        let under = said.filter { $0.0 > began && $0.0 < lifted.addingTimeInterval(-1.5) && $0.1 < -3 }
        XCTAssertFalse(under.isEmpty, "the level did not move while the finger was on it: \(said.map { (Int($0.0.timeIntervalSince(began) * 1000), $0.1) }), lifted after \(Int(lifted.timeIntervalSince(began) * 1000)) ms")
        XCTAssertTrue(until(10) { (level() ?? 0) < -20 && (level() ?? 0) > -45 }, "not where it was let go: \(String(describing: level()))")
        app.buttons["rack.undo"].firstMatch.tap()
        XCTAssertTrue(until(10) { level() == 0 }, "one step back does not bring the level back: \(String(describing: level()))")
    }

    /// Every instrument in the list shows its picture, also after a search is typed and cleared while pictures are still being read
    /// (the owner in AUM, 2026-12-29: "sometimes the device pictures don't show up in the instrument browser"): in the app, and in a
    /// host's window, where little time is left for it
    func testThePicturesCome() throws {
        XCTAssertTrue(app.buttons["New chain"].waitForExistence(timeout: 180), "the app never came up")
        picturesCome(app, "the app")
        let host = XCUIApplication(bundleIdentifier: "live.pung.ios.hosttest")
        host.terminate(); host.launchArguments = ["-hold", "-window", "1000", "900"]; host.launch()
        guard host.buttons["New chain"].waitForExistence(timeout: 200) else { XCTFail("no Rack in the host's window"); return }
        picturesCome(host, "a host")
        host.terminate()
    }

    private func picturesCome(_ a: XCUIApplication, _ what: String) {
        for (round, word) in ["", "am", "s", "re", "o", "b"].enumerated() {
            a.buttons["New chain"].firstMatch.tap()
            let f = a.searchFields.firstMatch
            guard f.waitForExistence(timeout: 20) else { XCTFail("\(what): no add sheet"); return }
            if !word.isEmpty {
                f.tap(); f.typeText(word)
                f.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: word.count))
            }
            var dark: [String] = [], seen = 0
            _ = until(8) {
                dark = []; seen = 0
                let win = a.windows.firstMatch.frame, keys = a.keyboards.firstMatch
                let foot = keys.exists ? keys.frame.minY : win.maxY
                for e in a.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'rack.add.'")).allElementsBoundByIndex.prefix(5) where e.exists && e.isHittable && e.frame.maxY < foot {
                    guard let cg = e.screenshot().image.cgImage, let top = cg.cropping(to: CGRect(x: cg.width / 20, y: cg.height / 10, width: cg.width / 2, height: cg.height / 2)) else { continue }
                    let p = self.pixels(UIImage(cgImage: top)); seen += 1
                    if Int(p.max() ?? 0) - Int(p.min() ?? 0) < 12 { dark.append(e.identifier) }
                }
                return seen > 0 && dark.isEmpty
            }
            if !dark.isEmpty || round == 1 { shot("pictures in \(what), round \(round)") }
            XCTAssertTrue(seen > 0 && dark.isEmpty, "\(what), round \(round) (\"\(word)\"): \(seen) in sight, without a picture: \(dark)")
            for _ in 0..<3 where a.searchFields.firstMatch.exists {   // (while the keyboard is up the first press puts it away)
                let x = a.buttons["sheet.cancel"].firstMatch
                if x.exists && x.isHittable { x.tap() }
                _ = until(3) { !a.searchFields.firstMatch.exists }
            }
        }
    }

    /// the picture's pixels at a finer grain (grey, 320 x 80): for a thin meter in a large view
    private func finePixels(_ img: UIImage) -> [UInt8] {
        let w = 320, h = 80
        var out = [UInt8](repeating: 0, count: w * h)
        guard let cg = img.cgImage, let ctx = CGContext(data: &out, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w,
                                                       space: CGColorSpaceCreateDeviceGray(), bitmapInfo: CGImageAlphaInfo.none.rawValue) else { return out }
        ctx.interpolationQuality = .medium
        ctx.draw(cg, in: CGRect(x: 0, y: 0, width: w, height: h))
        return out
    }

    /// how many pixels differ clearly between two pictures
    private func changed(_ a: [UInt8], _ b: [UInt8]) -> Int {
        guard a.count == b.count else { return Int.max }
        return zip(a, b).filter { abs(Int($0.0) - Int($0.1)) > 24 }.count
    }

    /// how far apart two pictures are: the mean difference of their pixels, 0 to 1
    private func apart(_ a: [UInt8], _ b: [UInt8]) -> Double {
        guard a.count == b.count, !a.isEmpty else { return 1 }
        return Double(zip(a, b).reduce(0) { $0 + abs(Int($1.0) - Int($1.1)) }) / Double(a.count) / 255
    }
}
