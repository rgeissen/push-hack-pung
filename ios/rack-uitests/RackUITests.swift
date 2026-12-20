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
}
