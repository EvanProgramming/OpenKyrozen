import XCTest

/// Drives the packaged, signed application. Only the provider runs as a local fixture.
final class WorkspaceAcceptance: XCTestCase {
    private struct Fixture: Decodable {
        let app: URL
        let home: URL
        let project: URL
        let evidence: URL
        let environment: [String: String]
    }

    private var fixture: Fixture!
    private var app: XCUIApplication!

    @MainActor override func setUpWithError() throws {
        try super.setUpWithError()
        continueAfterFailure = false
        let configuration = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "fixture", withExtension: "json"))
        fixture = try JSONDecoder().decode(Fixture.self, from: Data(contentsOf: configuration))
        app = XCUIApplication(url: fixture.app)
        app.launchEnvironment = fixture.environment
        app.launch()
        XCTAssertTrue(composer.waitForExistence(timeout: 70))
        waitForButton("New Conversation")
    }

    @MainActor override func tearDownWithError() throws {
        app?.terminate()
        try super.tearDownWithError()
    }

    @MainActor private var composer: XCUIElement {
        app.descendants(matching: .any).matching(identifier: "workspace.composer").firstMatch
    }

    @MainActor private func waitForButton(_ name: String, file: StaticString = #filePath, line: UInt = #line) {
        let button = app.buttons[name].firstMatch
        let enabled = NSPredicate(format: "exists == true AND enabled == true")
        let wait = XCTNSPredicateExpectation(predicate: enabled, object: button)
        XCTAssertEqual(XCTWaiter.wait(for: [wait], timeout: 70), .completed, file: file, line: line)
    }

    @MainActor private func send(_ message: String) {
        composer.click()
        composer.typeText(message)
        app.typeKey(.return, modifierFlags: .command)
    }

    @MainActor private func text(_ substring: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS[c] %@ OR value CONTAINS[c] %@", substring, substring)).firstMatch
    }

    @MainActor private func capture(_ name: String) throws {
        let shot = app.windows.firstMatch.screenshot()
        try shot.pngRepresentation.write(to: fixture.evidence.appendingPathComponent(name + ".png"))
        let attachment = XCTAttachment(screenshot: shot)
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }

    @MainActor func testWorkspaceTurnApprovalNavigationAndReopen() throws {
        XCTAssertTrue(text("What are we working on?").exists)
        try capture("workspace-new-conversation")
        send("Give me a local workspace overview.")
        XCTAssertTrue(text("The workspace is ready for review.").waitForExistence(timeout: 60))
        app.buttons["Activity"].firstMatch.click()
        XCTAssertTrue(text("Activity").waitForExistence(timeout: 7))
        try capture("workspace-conversation")
        app.buttons["Activity"].firstMatch.click()

        // Use the production folder panel and a harmless, disposable Git workspace.
        app.buttons["Open Project…"].firstMatch.click()
        app.typeKey("g", modifierFlags: [.command, .shift])
        app.typeText(fixture.project.path)
        app.typeKey(.return, modifierFlags: [])
        let open = app.buttons["Open Project"].firstMatch
        XCTAssertTrue(open.waitForExistence(timeout: 10))
        open.click()
        XCTAssertTrue(text("What are we working on?").waitForExistence(timeout: 30))
        send("/mode agent")
        XCTAssertTrue(text("Interaction mode set to agent").waitForExistence(timeout: 20))
        send("Please unstage the fixture file.")
        let allow = app.buttons["workspace.approval.allow"]
        XCTAssertTrue(allow.waitForExistence(timeout: 60))
        XCTAssertTrue(text("git reset HEAD -- sample.txt").exists)
        try capture("workspace-approval")
        app.buttons["Deny"].click()
        XCTAssertTrue(text("The fixture index was left alone.").waitForExistence(timeout: 30))
        let git = Process(), output = Pipe()
        git.executableURL = URL(fileURLWithPath: "/usr/bin/git")
        git.arguments = ["-C", fixture.project.path, "diff", "--cached", "--name-only"]
        git.standardOutput = output
        try git.run()
        git.waitUntilExit()
        XCTAssertEqual(git.terminationStatus, 0)
        XCTAssertEqual(String(decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self), "sample.txt\n")
        send("Please unstage the fixture file after review.")
        XCTAssertTrue(allow.waitForExistence(timeout: 30))
        allow.click()
        XCTAssertTrue(text("The unstaging operation finished.").waitForExistence(timeout: 30))
        app.buttons["Activity"].firstMatch.click()
        try capture("workspace-tool-review")
        app.buttons["Activity"].firstMatch.click()

        // Reopen a saved global chat from the sidebar, then verify that selection survives relaunch.
        let globalChat = app.descendants(matching: .cell).containing(.staticText, identifier: "Give me a local workspace overview.").firstMatch
        if globalChat.waitForExistence(timeout: 5) { globalChat.click() }
        else { text("Give me a local workspace overview.").click() }
        XCTAssertTrue(text("The workspace is ready for review.").waitForExistence(timeout: 20))
        app.terminate()
        app.launch()
        XCTAssertTrue(text("The workspace is ready for review.").waitForExistence(timeout: 70))
        XCTAssertFalse(text("The fixture index was left alone.").exists)
    }
}
