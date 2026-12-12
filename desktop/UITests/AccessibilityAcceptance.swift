import AppKit
import ApplicationServices
import Foundation

// A second native driver for Macs that authorize Accessibility but cannot initialize XCTest automation.
// Every lookup and action is scoped to the packaged app's PID. Screenshots contain only its window.
struct NativeFixture: Decodable {
    let app, project, evidence: URL
    let environment: [String: String]
}

struct AcceptanceFailure: Error, CustomStringConvertible { let description: String }

func attribute<T>(_ node: AXUIElement, _ name: String) -> T? {
    var value: CFTypeRef?
    guard AXUIElementCopyAttributeValue(node, name as CFString, &value) == .success else { return nil }
    return value as? T
}

func until<T>(_ message: String, timeout: TimeInterval = 45, _ read: () -> T?) throws -> T {
    let deadline = Date().addingTimeInterval(timeout)
    repeat {
        if let value = read() { return value }
        RunLoop.current.run(until: Date().addingTimeInterval(0.12))
    } while Date() < deadline
    throw AcceptanceFailure(description: message)
}

final class NativeWindow {
    let fixture: NativeFixture
    let process: Process
    var root: AXUIElement { AXUIElementCreateApplication(process.processIdentifier) }

    init(_ fixture: NativeFixture, appearance: String? = nil) throws {
        self.fixture = fixture
        let child = Process()
        child.executableURL = fixture.app.appendingPathComponent("Contents/MacOS/OpenKyrozenDesktop")
        if let appearance {
            child.arguments = ["-AppleInterfaceStyle", appearance, "-NSRequiresAquaSystemAppearance", appearance == "Light" ? "YES" : "NO"]
        }
        child.environment = fixture.environment.merging(["PATH": ProcessInfo.processInfo.environment["PATH"] ?? "/usr/bin:/bin"]) { value, _ in value }
        child.currentDirectoryURL = URL(fileURLWithPath: fixture.environment["HOME"]!)
        process = child
        try child.run()
        do {
            _ = try until("The packaged app did not become ready.", timeout: 80) { self.find("New Conversation", role: "AXButton", enabled: true) }
            NSRunningApplication(processIdentifier: child.processIdentifier)?.activate(options: [.activateAllWindows])
            AXUIElementSetAttributeValue(root, kAXFrontmostAttribute as CFString, true as CFTypeRef)
            _ = try until("The fixture window did not become active.", timeout: 8) {
                NSRunningApplication(processIdentifier: child.processIdentifier)?.isActive == true ? true : nil
            }
        } catch {
            close()
            throw error
        }
    }

    func close() {
        guard process.isRunning else { return }
        NSRunningApplication(processIdentifier: process.processIdentifier)?.terminate()
        let deadline = Date().addingTimeInterval(8)
        while process.isRunning && Date() < deadline { RunLoop.current.run(until: Date().addingTimeInterval(0.15)) }
        if process.isRunning { process.terminate() }
    }

    func find(_ label: String, role: String? = nil, contains: Bool = false, enabled: Bool = false) -> AXUIElement? {
        var queue = attribute(root, "AXWindows") as [AXUIElement]? ?? []
        var cursor = 0
        while cursor < queue.count {
            let element = queue[cursor]
            cursor += 1
            if (role == nil || attribute(element, "AXRole") as String? == role) &&
                (!enabled || attribute(element, "AXEnabled") as Bool? == true) {
                for property in ["AXIdentifier", "AXDescription", "AXTitle", "AXValue"] {
                    if let value: String = attribute(element, property), contains ? value.contains(label) : value == label {
                        return element
                    }
                }
            }
            if let children: [AXUIElement] = attribute(element, "AXChildren") { queue.append(contentsOf: children) }
        }
        return nil
    }

    func press(_ label: String) throws {
        let target = try until("Missing button: \(label)") { find(label, role: "AXButton", enabled: true) }
        let result = AXUIElementPerformAction(target, kAXPressAction as CFString)
        guard result == .success else { throw AcceptanceFailure(description: "Cannot press \(label): \(result.rawValue)") }
    }

    func send(_ text: String) throws {
        let input = try until("The composer is missing") { find("workspace.composer") }
        let set = AXUIElementSetAttributeValue(input, kAXValueAttribute as CFString, text as CFTypeRef)
        guard set == .success else { throw AcceptanceFailure(description: "Cannot edit the native composer: \(set.rawValue)") }
        try press("Send message")
    }

    func expect(_ text: String) throws {
        _ = try until("No visible text matching ‘\(text)’") { find(text, contains: true) }
    }

    func capture(_ name: String) throws {
        let windows = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
        guard let window = windows.first(where: {
            $0[kCGWindowOwnerPID as String] as? Int32 == process.processIdentifier && $0[kCGWindowLayer as String] as? Int == 0
        }), let id = window[kCGWindowNumber as String] as? Int else { throw AcceptanceFailure(description: "Fixture window is unavailable.") }
        let capture = Process()
        capture.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
        capture.arguments = ["-x", "-o", "-l", String(id), fixture.evidence.appendingPathComponent(name + ".png").path]
        try capture.run()
        capture.waitUntilExit()
        guard capture.terminationStatus == 0 else { throw AcceptanceFailure(description: "Window capture failed.") }
    }
}

func exercise(_ fixture: NativeFixture) throws {
    let first = try NativeWindow(fixture)
    defer { first.close() }
    try first.expect("What are we working on?")
    try first.capture("workspace-new-conversation")
    try first.send("Give me a local workspace overview.")
    try first.expect("The workspace is ready for review.")
    try first.press("Activity")
    try first.expect("Conversation activity")
    try first.capture("workspace-conversation")
    try first.press("Activity")
    // Project selection through the public slash command uses the same scope binder as the folder panel.
    try first.send("/project " + fixture.project.path)
    try first.expect("What are we working on?")
    try first.send("/mode agent")
    try first.expect("Interaction mode set to agent.")
    try first.send("Please unstage the fixture file.")
    try first.expect("git reset HEAD -- sample.txt")
    try first.capture("workspace-approval")
    try first.press("Deny")
    try first.expect("The fixture index was left alone.")
    let git = Process(), staged = Pipe()
    git.executableURL = URL(fileURLWithPath: "/usr/bin/git")
    git.arguments = ["-C", fixture.project.path, "diff", "--cached", "--name-only"]
    git.standardOutput = staged
    try git.run()
    git.waitUntilExit()
    guard git.terminationStatus == 0,
          String(decoding: staged.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self) == "sample.txt\n" else {
        throw AcceptanceFailure(description: "Denying the action changed the fixture index.")
    }
    try first.send("Please unstage the fixture file after review.")
    try first.expect("git reset HEAD -- sample.txt")
    try first.press("Allow Once")
    try first.expect("The unstaging operation finished.")
    try first.press("Activity")
    try first.expect("Conversation activity")
    try first.capture("workspace-tool-review")
    try first.press("Activity")

    let chat = try until("The original global conversation is not in the sidebar.") {
        first.find("Give me a local workspace overview.")
    }
    var item: AXUIElement? = chat
    while let current = item, attribute(current, "AXRole") as String? != "AXRow" {
        var parent: CFTypeRef?
        guard AXUIElementCopyAttributeValue(current, kAXParentAttribute as CFString, &parent) == .success, let parent else { break }
        item = (parent as! AXUIElement)
    }
    guard let row = item, AXUIElementSetAttributeValue(row, kAXSelectedAttribute as CFString, true as CFTypeRef) == .success else {
        throw AcceptanceFailure(description: "Could not select the saved sidebar conversation.")
    }
    try first.expect("The workspace is ready for review.")
    first.close()
    let restored = try NativeWindow(fixture, appearance: "Light")
    defer { restored.close() }
    try restored.expect("The workspace is ready for review.")
    try restored.capture("workspace-restored")
    guard restored.find("The fixture index was left alone.", contains: true) == nil else {
        throw AcceptanceFailure(description: "Messages from another workspace were restored.")
    }
}

do {
    guard AXIsProcessTrusted(), CGPreflightScreenCaptureAccess() else {
        throw AcceptanceFailure(description: "This optional driver requires existing macOS Accessibility and Screen Recording permissions.")
    }
    let fixture = try JSONDecoder().decode(NativeFixture.self, from: Data(contentsOf: URL(fileURLWithPath: CommandLine.arguments[1])))
    try exercise(fixture)
    print("PASS: native window, conversation, inspector, denial, approval, scoped navigation, relaunch")
} catch {
    FileHandle.standardError.write(Data("Native acceptance failed: \(error)\n".utf8))
    exit(1)
}
