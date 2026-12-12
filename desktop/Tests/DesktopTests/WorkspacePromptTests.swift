import XCTest
@testable import OpenKyrozenDesktop

@MainActor final class WorkspacePromptTests: XCTestCase {
    func testRedactedCustomProviderMarkerStillMasksAPIKey() {
        let prompt: [String: Any] = ["kind": "custom_provider", "field": "api_key", "secret": "<redacted>", "current": "fixture"]
        XCTAssertTrue(ConfigurationPrompt.usesSecureInput(prompt))
        XCTAssertEqual(ConfigurationPrompt.initialValue(for: prompt), "")
        XCTAssertTrue(ConfigurationPrompt.usesSecureInput(["kind": "provider_input", "secret": true]))
        XCTAssertFalse(ConfigurationPrompt.usesSecureInput(["kind": "custom_provider", "field": "base_url", "secret": "<redacted>"]))
    }

    func testUnconfiguredLearningStartsWithValidLocalChoice() {
        for mode in ["", "unconfigured", "local", "remote"] {
            let prompt: [String: Any] = ["kind": "self_learning", "runtime": ["mode": mode]]
            XCTAssertEqual(ConfigurationPrompt.initialValue(for: prompt), mode == "remote" ? "remote" : "local")
        }
    }
}
