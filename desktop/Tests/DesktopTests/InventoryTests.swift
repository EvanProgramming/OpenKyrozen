import XCTest
@testable import OpenKyrozenDesktop

final class InventoryTests: XCTestCase {
    private var repository: URL {
        var path = URL(fileURLWithPath: #filePath)
        for _ in 0..<4 { path.deleteLastPathComponent() }
        return path
    }

    func testAllPublishedRoutesHaveANativeWorkflowOrServiceIntegration() throws {
        let inventory = try String(contentsOf: repository.appendingPathComponent("docs/tool-inventory.md"), encoding: .utf8)
        // These endpoints are reached by the native conversation, operating system,
        // or external clients. The other routes must exist in the real form catalog.
        let equivalents = [
            "GET /", "POST /api/auth/session", "DELETE /api/auth/session", // browser client and cookie authentication
            "POST /api/chat", "POST /api/chat/stream", "POST /api/chat/{id}/cancel", // private interactive pipe
            "GET /api/v2/sessions", "GET /api/v2/sessions/{id}", // sidebar and transcript
            "POST /api/v2/sessions/{id}/history/{id}/rollback", // native confirmation captures expected head
            "GET /api/memory", // library uses the scoped v2 search
            "POST /api/voice/transcribe", "GET /api/voice/speak", // macOS Speech and AVFoundation
            "GET /api/v2/fast/diagnostics", // compatibility alias for System One
            "POST /mcp", // authenticated local listener
        ]
        func normalise(_ value: String) -> String {
            value.replacingOccurrences(of: #"\{[^}]+\}"#, with: "{id}", options: .regularExpression)
        }
        let listed = Set(inventory.components(separatedBy: .newlines).compactMap { row -> String? in
            let parts = row.split(separator: "`")
            guard parts.count >= 4, ["GET", "POST", "DELETE", "PUT", "PATCH"].contains(parts[1]) else { return nil }
            return normalise(String(parts[1]) + " " + String(parts[3]))
        })
        let forms = LibrarySection.allCases.flatMap(\.actions).filter { ["GET", "POST", "DELETE"].contains($0.method) }
        XCTAssertEqual(Set(forms.map { normalise($0.method + " " + $0.path) }).union(equivalents), listed)
    }

    func testEveryCanonicalTerminalCommandIsDiscoverable() throws {
        let source = try String(contentsOf: repository.appendingPathComponent("tui/slash.go"), encoding: .utf8)
        let expression = try NSRegularExpression(pattern: #"\{name: "([^"]+)""#)
        let names = expression.matches(in: source, range: NSRange(source.startIndex..., in: source)).compactMap {
            Range($0.range(at: 1), in: source).map { "/" + source[$0] }
        }
        XCTAssertEqual(Set(names), Set(DesktopCommands.names))
    }
}
