import XCTest
@testable import OpenKyrozenDesktop

final class DesktopTests: XCTestCase {
    private func packet(_ value: JSONObject) throws -> Data {
        var bytes = try JSONSerialization.data(withJSONObject: value)
        bytes.append(10)
        return bytes
    }

    func testFramesPreserveFragmentedUnicodeAndMultipleEvents() throws {
        var frames = RuntimeFrames()
        let first = try packet(["v": 1, "event": "stream_delta", "text": "世界🟢"])
        let second = try packet(["v": 1, "event": "response", "text": "done"])
        let pivot = try XCTUnwrap(first.firstIndex(of: 0xf0))
        XCTAssertTrue(try frames.receive(first.prefix(pivot + 1)).isEmpty)
        let events = try frames.receive(first.dropFirst(pivot + 1) + second)
        XCTAssertEqual(events.compactMap { $0["text"] as? String }, ["世界🟢", "done"])
    }

    func testLivePipeDeliversShortEventWhileChildWaitsForNextCommand() throws {
        let ready = expectation(description: "First frame before EOF")
        let stopped = expectation(description: "Child stopped")
        let script = #"read first; echo '{"v":1,"event":"ready"}'; read second"#
        let child = RuntimeConnection(executable: URL(fileURLWithPath: "/bin/sh"), arguments: ["-c", script], onEvent: { event in
            if event["event"] as? String == "ready" { ready.fulfill() }
        }, onExit: { _ in stopped.fulfill() })
        try child.start()
        try child.send(["command": "start"])
        wait(for: [ready], timeout: 3)
        child.stop()
        wait(for: [stopped], timeout: 3)
    }

    func testChunkedNavigationRejectsMissingPieces() throws {
        let navigation = try JSONSerialization.data(withJSONObject: ["v": 1, "event": "navigation", "groups": []] as JSONObject)
        var frames = RuntimeFrames()
        func chunk(_ index: Int, _ data: Data) throws -> Data {
            try packet(["v": 1, "event": "desktop_chunk", "transfer_id": "a", "total": 2, "index": index, "base64": data.base64EncodedString()])
        }
        XCTAssertThrowsError(try frames.receive(chunk(1, navigation.suffix(9))))
        XCTAssertTrue(try frames.receive(chunk(0, navigation.dropLast(9))).isEmpty)
        XCTAssertEqual(try frames.receive(chunk(1, navigation.suffix(9))).first?["event"] as? String, "navigation")
    }

    func testBoundedLinesRejectInvalidProtocolAndOversizePackets() {
        var frames = RuntimeFrames()
        XCTAssertThrowsError(try frames.receive(Data(repeating: 0x20, count: RuntimeFrames.lineLimit + 1)))
        XCTAssertThrowsError(try RuntimeFrames.decode(Data(#"{"v":2,"event":"ready"}"#.utf8)))
    }

    func testParametersBindActiveSessionAndRejectPathTraversal() throws {
        let action = LibraryAction("Run details", "GET", "/api/v2/agents/runs/{id}", [.init("id", "ID")], initial: ["session_id": "{session}"])
        XCTAssertThrowsError(try action.parameters(["id": "../tasks"], session: "chat-1", advanced: ""))
        let (path, params) = try action.parameters(["id": "run-123"], session: "chat-1", advanced: "")
        XCTAssertEqual(path, "/api/v2/agents/runs/run-123")
        XCTAssertEqual(params["session_id"] as? String, "chat-1")
    }

    func testTaskFormRequiresAnActionAndSendsNativeToolArguments() throws {
        let task = try XCTUnwrap(LibrarySection.tasks.actions.first { $0.title == "Create task" })
        var fields = ["description": "Read release notes"]
        XCTAssertThrowsError(try task.parameters(fields, session: "chat-one", advanced: ""))
        fields["action"] = "read_file"
        fields["args"] = "notes.txt"
        let (_, payload) = try task.parameters(fields, session: "chat-one", advanced: "")
        XCTAssertEqual(payload["action"] as? String, "read_file")
        XCTAssertEqual(payload["args"] as? String, "notes.txt")
        XCTAssertEqual(payload["session_id"] as? String, "chat-one")
        fields.removeValue(forKey: "args")
        XCTAssertEqual(try task.parameters(fields, session: "chat-one", advanced: "").1["args"] as? String, "")
    }

    func testBenchmarkFormValidatesTimeoutAndPreservesRunnerCommands() throws {
        let benchmark = try XCTUnwrap(LibrarySection.maintenance.actions.first { $0.path == "benchmark" })
        var fields = ["cases": "/tmp/cases.jsonl", "clean_runner": "baseline", "evolved_runner": "candidate",
                      "timeout": "1.5", "ablation": "no-memory=run --mode=plain\nno-skills=run --disable-skills"]
        let (_, payload) = try benchmark.parameters(fields, session: "chat-one", advanced: "")
        XCTAssertEqual(payload["timeout"] as? Double, 1.5)
        XCTAssertEqual(payload["ablation"] as? [String], ["no-memory=run --mode=plain", "no-skills=run --disable-skills"])
        fields["timeout"] = "0"
        XCTAssertThrowsError(try benchmark.parameters(fields, session: "chat-one", advanced: ""))
        fields["timeout"] = "10"
        fields["ablation"] = "missing command"
        XCTAssertThrowsError(try benchmark.parameters(fields, session: "chat-one", advanced: ""))
    }

    @MainActor
    func testApprovalOnlyEnablesAfterAllMatchingChunks() async {
        let store = DesktopStore()
        let start: JSONObject = ["event": "prompt", "kind": "approval", "request_id": "a", "details_complete": false, "args": "first"]
        store.receive(start)
        store.receive(["event": "approval_detail", "request_id": "b", "index": 1, "total": 2, "text": "unrelated"])
        store.receive(["event": "approval_detail_complete", "request_id": "a"])
        XCTAssertEqual(store.approval?["details_complete"] as? Bool, false)
        store.receive(["event": "approval_detail", "request_id": "a", "index": 1, "total": 2, "text": "second"])
        store.receive(["event": "approval_detail_complete", "request_id": "a"])
        XCTAssertEqual(store.approval?["args"] as? String, "firstsecond")
        XCTAssertEqual(store.approval?["details_complete"] as? Bool, true)
        store.receive(start)
        store.receive(["event": "approval_detail", "request_id": "a", "index": 2, "total": 3, "text": "missing"])
        store.receive(["event": "approval_detail_complete", "request_id": "a"])
        XCTAssertEqual(store.approval?["details_complete"] as? Bool, false)
    }

    @MainActor
    func testInterleavedApprovalsKeepTheirOwnDetailsAndExpireIndependently() async {
        let store = DesktopStore()
        for id in ["first", "second"] {
            store.receive(["event": "prompt", "kind": "approval", "request_id": id, "details_complete": false, "args": id])
        }
        store.receive(["event": "approval_detail", "request_id": "second", "index": 1, "total": 2, "text": "-two"])
        store.receive(["event": "approval_detail_complete", "request_id": "second"])
        XCTAssertEqual(store.approval?["args"] as? String, "first")
        XCTAssertEqual(store.approval?["details_complete"] as? Bool, false)
        store.receive(["event": "approval_closed", "request_id": "first"])
        XCTAssertEqual(store.approval?["args"] as? String, "second-two")
        XCTAssertEqual(store.approval?["details_complete"] as? Bool, true)
    }

    @MainActor
    func testRejectedUnicodeDraftAndFileSelectionStayInComposer() async {
        let store = DesktopStore()
        store.ready = true
        store.configured = true
        store.draft = String(repeating: "👨‍👩‍👧‍👦", count: 3000)
        let file = URL(fileURLWithPath: "/tmp/example.txt")
        store.attachments = [file]
        store.send()
        XCTAssertFalse(store.busy)
        XCTAssertTrue(store.entries.isEmpty)
        XCTAssertEqual(store.draft.count, 3000)
        XCTAssertEqual(store.attachments, [file])
        XCTAssertNotNil(store.errorMessage)
    }

    @MainActor
    func testScopeSwitchReplacesTranscriptAndClearsPendingDecision() async throws {
        let name = "desktop-tests-" + UUID().uuidString
        let prefs = try XCTUnwrap(UserDefaults(suiteName: name))
        defer { prefs.removePersistentDomain(forName: name) }
        let store = DesktopStore(defaults: prefs)
        store.receive(["event": "navigation", "active_scope_id": "A", "active_session_id": "a", "messages": [["role": "user", "text": "one"]]])
        store.receive(["event": "stream_delta", "request_id": "turn", "text": "par"])
        store.receive(["event": "response", "request_id": "turn", "text": "full"])
        XCTAssertEqual(store.entries.map(\.text), ["one", "full"])
        store.receive(["event": "prompt", "kind": "approval", "request_id": "review"])
        store.receive(["event": "navigation", "active_scope_id": "B", "active_session_id": "b", "messages": [["role": "user", "text": "two"]]])
        store.receive(["event": "subagent", "session_id": "a", "agent": ["run_id": "wrong"]])
        XCTAssertNil(store.approval)
        XCTAssertTrue(store.agents.isEmpty)
        XCTAssertEqual(store.entries.map(\.text), ["two"])
        store.receive(["event": "navigation", "replace_transcript": true, "active_scope_id": "B", "active_session_id": "b",
                       "messages": [["role": "user", "text": "restored"]]])
        XCTAssertEqual(store.entries.map(\.text), ["restored"])
    }
}
