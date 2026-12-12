import XCTest

/// Drives the packaged, signed application. Only the provider runs as a local fixture.
final class WorkspaceAcceptance: XCTestCase {
    private struct Fixture: Decodable {
        let app: URL
        let home: URL
        let project: URL
        let evidence: URL
        let environment: [String: String]
        let hostedRunner: Bool
    }

    private var fixture: Fixture!
    private var app: XCUIApplication!

    @MainActor override func setUpWithError() throws {
        try super.setUpWithError()
        continueAfterFailure = false
        let configuration = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "fixture", withExtension: "json"))
        fixture = try JSONDecoder().decode(Fixture.self, from: Data(contentsOf: configuration))
        if fixture.hostedRunner {
            addUIInterruptionMonitor(withDescription: "Loopback Python fixture privacy prompt") { alert in
                self.dismissFixtureNetworkPrompt(in: alert)
            }
        }
        app = XCUIApplication(url: fixture.app)
        app.launchEnvironment = fixture.environment
        app.launch()
        if fixture.hostedRunner {
            let notifications = XCUIApplication(bundleIdentifier: "com.apple.UserNotificationCenter")
            if notifications.state != .notRunning {
                for panel in notifications.windows.allElementsBoundByIndex where dismissFixtureNetworkPrompt(in: panel) { break }
            }
        }
        XCTAssertTrue(composer.waitForExistence(timeout: 70))
        waitUntilReady()
        // Interruption monitors run on interactions, even when the underlying window is already visible.
        composer.click()
    }

    @MainActor override func tearDownWithError() throws {
        app?.terminate()
        try super.tearDownWithError()
    }

    @MainActor private func dismissFixtureNetworkPrompt(in panel: XCUIElement) -> Bool {
        let title = "Allow “Python” to find devices on local networks?"
        let matches = panel.label == title || panel.title == title || panel.staticTexts.allElementsBoundByIndex.contains {
            $0.label == title || $0.value as? String == title
        }
        guard matches else { return false }
        let deny = panel.buttons["Don’t Allow"].firstMatch
        guard deny.exists else { return false }
        deny.click()
        return true
    }

    @MainActor private var window: XCUIElement { app.windows.firstMatch }

    @MainActor private func identified(_ id: String) -> XCUIElementQuery {
        window.descendants(matching: .any).matching(identifier: id)
    }

    @MainActor private var composer: XCUIElement { identified("workspace.composer").firstMatch }

    @MainActor private func waitFor(_ condition: @escaping @MainActor () -> Bool, timeout: TimeInterval = 70,
                                    file: StaticString = #filePath, line: UInt = #line) {
        let deadline = Date().addingTimeInterval(timeout)
        repeat {
            if condition() { return }
            RunLoop.current.run(until: Date().addingTimeInterval(0.2))
        } while Date() < deadline
        XCTFail("Timed out waiting for the packaged workspace", file: file, line: line)
    }

    @MainActor private func waitUntilReady(file: StaticString = #filePath, line: UInt = #line) {
        let button = window.buttons["New Conversation"].firstMatch
        waitFor({ button.exists && button.isEnabled }, file: file, line: line)
    }

    @MainActor private func send(_ message: String) {
        waitUntilReady()
        composer.click()
        composer.typeText(message)
        let sendButton = window.buttons["Send message"].firstMatch
        waitFor { sendButton.exists && sendButton.isEnabled }
        sendButton.click()
    }

    // Native selectable text can expose its content as AXValue or AXLabel. Resolve
    // the known workspace elements before reading content to avoid walking system views.
    @MainActor private func content(_ element: XCUIElement, includes text: String) -> Bool {
        let value = element.value
        return [value as? String, (value as? NSAttributedString)?.string, element.label, element.title]
            .compactMap { $0 }.contains { $0.contains(text) }
    }

    @MainActor private func message(_ text: String) -> Bool {
        identified("workspace.transcript.message").allElementsBoundByIndex.contains { content($0, includes: text) }
    }

    @MainActor private func inspectActivity(_ show: Bool) {
        let toggle = window.buttons["workspace.activity.toggle"].firstMatch
        toggle.click()
        waitFor { toggle.value as? String == (show ? "Shown" : "Hidden") }
    }

    @MainActor private func capture(_ name: String) throws {
        let shot = window.screenshot()
        try shot.pngRepresentation.write(to: fixture.evidence.appendingPathComponent(name + ".png"))
        let attachment = XCTAttachment(screenshot: shot)
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }

    @MainActor func testWorkspaceTurnApprovalNavigationAndReopen() throws {
        let welcome = identified("workspace.welcome.heading").firstMatch
        XCTAssertTrue(welcome.waitForExistence(timeout: 30))
        XCTAssertTrue(content(welcome, includes: "What are we working on?"))
        try capture("workspace-new-conversation")
        let globalQuestion = "Give me a local workspace overview."
        let globalResponse = "The workspace is ready for review."
        send(globalQuestion)
        waitFor { self.message(globalResponse) }
        inspectActivity(true)
        try capture("workspace-conversation")
        inspectActivity(false)

        // Use the same public project navigation command as a user with a folder path.
        send("/project " + fixture.project.path)
        XCTAssertTrue(welcome.waitForExistence(timeout: 30))
        XCTAssertTrue(window.buttons["Explore This Project"].waitForExistence(timeout: 30))
        send("/mode agent")
        waitFor { self.message("Interaction mode set to agent.") }
        send("Please unstage the fixture file.")
        let allow = app.buttons["workspace.approval.allow"].firstMatch
        let details = app.descendants(matching: .any).matching(identifier: "workspace.approval.details").firstMatch
        waitFor { allow.exists && allow.isEnabled && details.exists }
        XCTAssertTrue(content(details, includes: "git reset HEAD -- sample.txt"))
        try capture("workspace-approval")
        app.buttons["Deny"].firstMatch.click()
        let denialResponse = "The fixture index was left alone."
        waitFor { self.message(denialResponse) }
        let git = Process(), output = Pipe()
        git.executableURL = URL(fileURLWithPath: "/usr/bin/git")
        git.arguments = ["-C", fixture.project.path, "diff", "--cached", "--name-only"]
        git.standardOutput = output
        try git.run()
        git.waitUntilExit()
        XCTAssertEqual(git.terminationStatus, 0)
        XCTAssertEqual(String(decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self), "sample.txt\n")
        send("Please unstage the fixture file after review.")
        waitFor { allow.exists && allow.isEnabled && details.exists }
        XCTAssertTrue(content(details, includes: "git reset HEAD -- sample.txt"))
        allow.click()
        waitFor { self.message("The unstaging operation finished.") }
        waitUntilReady()
        inspectActivity(true)
        try capture("workspace-tool-review")
        inspectActivity(false)

        let history = identified("workspace.history.chat")
        let globalChat = try XCTUnwrap(history.allElementsBoundByIndex.first { content($0, includes: globalQuestion) })
        globalChat.click()
        waitFor { self.message(globalResponse) }
        app.terminate()
        app.launch()
        waitUntilReady()
        waitFor { self.message(globalResponse) }
        XCTAssertFalse(message(denialResponse))
        try capture("workspace-restored")
    }
}
