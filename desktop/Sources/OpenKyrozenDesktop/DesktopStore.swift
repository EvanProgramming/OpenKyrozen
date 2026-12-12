import AppKit
import Combine

struct TranscriptEntry: Identifiable {
    let id = UUID()
    let role: String
    var text: String
}

@MainActor
final class DesktopStore: ObservableObject {
    @Published var draft = ""
    @Published var entries: [TranscriptEntry] = []
    @Published var groups: [JSONObject] = []
    @Published var status = "Opening workspace…"
    @Published var busy = false
    @Published var ready = false
    @Published var provider = ""
    @Published var model = ""
    @Published var mode = "auto"
    @Published var project = ""
    @Published var sessionID = ""
    @Published var scopeID = ""
    @Published var prompt: JSONObject?
    private struct ApprovalReview {
        var fields: JSONObject
        var next = 1
        var total: Int?
        var damaged = false
    }
    @Published private var reviews: [ApprovalReview] = []
    var approval: JSONObject? { reviews.first?.fields }
    @Published var question: JSONObject?
    @Published var plan: JSONObject?
    @Published var workingPlan: JSONObject?
    @Published var agents: [JSONObject] = []
    @Published var activity: [String] = []
    @Published var attachments: [URL] = []
    @Published var showLibrary = false
    var librarySection = LibrarySection.tasks
    @Published var graph: JSONObject = [:]
    @Published var interaction: JSONObject = [:]
    @Published var usage: JSONObject = [:]
    @Published var errorMessage: String?
    @Published var showGitHubSignIn = false
    @Published var dictating = false
    @Published var configured = false
    @Published var connected = false
    private var connection: RuntimeConnection?
    private var generation = UUID()
    private var callbacks: [String: (Int, Any) -> Void] = [:]
    private var streamRows: [String: UUID] = [:]
    private var scopedRequests: [String: String] = [:]
    private var recentRequests: [String] = []
    private var pendingSubmission: (id: String, row: UUID, draft: String, files: [URL])?
    private var staging = false
    private var startupRequest = ""
    let speech = DesktopSpeech()
    let installer = BrowserSupport()
    let gitHubLogin = BrowserSupport()
    let defaults: UserDefaults
    init(defaults: UserDefaults = DesktopStore.applicationDefaults()) { self.defaults = defaults }

    nonisolated static func applicationDefaults() -> UserDefaults {
        let prefix = "dev.openkyrozen.tests."
        if let suite = ProcessInfo.processInfo.environment["OPENKYROZEN_UI_TEST_DEFAULTS"],
           suite.hasPrefix(prefix), UUID(uuidString: String(suite.dropFirst(prefix.count))) != nil,
           let defaults = UserDefaults(suiteName: suite) { return defaults }
        return .standard
    }

    func start() {
        guard connection == nil else { return }
        status = "Opening workspace…"
        let id = UUID()
        generation = id
        let child = RuntimeConnection(defaults: defaults, onEvent: { [weak self] event in
            guard self?.generation == id else { return }
            self?.receive(event)
        }, onExit: { [weak self] reason in
            guard let self, generation == id else { return }
            resetConnection(reason)
        })
        connection = child
        do {
            try child.start()
            connected = true
            let saved = defaults.string(forKey: "lastProject") ?? ""
            var fields: JSONObject = !saved.isEmpty && FileManager.default.fileExists(atPath: saved)
                ? ["project": saved] : ["global": true]
            if let previous = defaults.string(forKey: "lastSession"), let scope = defaults.string(forKey: "lastScope") {
                fields["resume_session_id"] = previous
                fields["resume_scope_id"] = scope
            }
            startupRequest = request("start", fields) ?? ""
        } catch { resetConnection(error.localizedDescription) }
    }

    func stop(completion: (() -> Void)? = nil) {
        generation = UUID()
        if let connection { connection.stop(completion: completion) } else { completion?() }
        connection = nil
        installer.cancel()
        gitHubLogin.cancel()
        speech.stop()
    }

    private func resetConnection(_ reason: String) {
        connection?.stop()
        connection = nil
        connected = false
        ready = false
        busy = false
        staging = false
        status = reason
        reviews.removeAll()
        question = nil
        plan = nil
        prompt = nil
        let waiting = callbacks
        callbacks.removeAll()
        for callback in waiting.values { callback(503, ["detail": reason]) }
    }

    @discardableResult
    func request(_ type: String, _ fields: JSONObject = [:], completion: ((Int, Any) -> Void)? = nil) -> String? {
        let id = fields["request_id"] as? String ?? UUID().uuidString
        var payload = fields
        payload["request_id"] = id
        payload["command"] = type
        payload["v"] = 1
        if ["desktop_api", "desktop_server", "desktop_maintenance"].contains(type) {
            payload["scope_id"] = scopeID
            payload["session_id"] = sessionID
        }
        if !["start", "navigate"].contains(type), !sessionID.isEmpty {
            scopedRequests[id] = sessionID
            recentRequests.append(id)
            if recentRequests.count > 512 { scopedRequests.removeValue(forKey: recentRequests.removeFirst()) }
        }
        do {
            guard let connection else { throw DesktopFailure("The runtime is offline. Reconnect to continue.") }
            if let completion { callbacks[id] = completion }
            try connection.send(payload)
        } catch {
            callbacks.removeValue(forKey: id)
            if let completion { completion(503, ["detail": error.localizedDescription]) }
            else { errorMessage = error.localizedDescription }
            return nil
        }
        return id
    }

    func send() {
        guard !busy, !staging, ready, !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !attachments.isEmpty else { return }
        let message = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        if message.hasPrefix("/"), attachments.isEmpty {
            draft = ""
            command(message)
            return
        }
        guard configured else { command("/provider"); return }
        guard message.unicodeScalars.count <= 12_000 else { errorMessage = "Messages can contain up to 12,000 Unicode characters."; return }
        let turnID = UUID().uuidString
        let submission: JSONObject = ["request_id": turnID, "text": message]
        do {
            _ = try RuntimeConnection.packet(submission.merging(["command": "submit", "v": 1]) { _, new in new })
        } catch { errorMessage = error.localizedDescription; return }
        func submit() {
            guard request("submit", submission) != nil else { return }
            let row = TranscriptEntry(role: "user", text: message.isEmpty ? "Attached files" : message)
            pendingSubmission = (turnID, row.id, draft, attachments)
            entries.append(row)
            busy = true
            status = "Sending…"
            draft = ""
            attachments.removeAll()
        }
        if attachments.isEmpty { submit(); return }
        let paths = attachments.map { "'" + $0.path.replacingOccurrences(of: "'", with: "'\\''") + "'" }.joined(separator: " ")
        staging = true
        busy = true
        request("command", ["name": "attach", "args": paths]) { [weak self] code, result in
            guard let self else { return }
            staging = false
            busy = false
            if code == 200 { submit() } else { errorMessage = Self.errorText(result) }
        }
    }

    func command(_ value: String) {
        let name = value.split(separator: " ", maxSplits: 1).first?.lowercased() ?? ""
        if name == "/settings" { NotificationCenter.default.post(name: .desktopSettings, object: nil); return }
        if name == "/update" { Task { await checkForUpdates() }; return }
        if ["/quit", "/exit"].contains(name) { NSApp.terminate(nil); return }
        if name == "/rollback" || name == "/history" { librarySection = .history; showLibrary = true; NotificationCenter.default.post(name: .desktopHistory, object: nil); return }
        request("command", ["name": value])
    }

    func cancel() { request("command", ["name": "cancel"]) }
    func newChat() { guard ready, !busy else { return }; request("navigate", ["action": "new"]) }
    func navigate(_ scope: String, _ session: String) {
        guard ready, !busy, session != sessionID || scope != scopeID else { return }
        request("navigate", ["action": "switch", "scope_id": scope, "session_id": session])
    }
    func restoreGlobal() {
        guard let global = groups.first(where: { $0["scope"] as? String == "global" }),
              let scope = global["scope_id"] as? String else { return }
        if let chats = global["chats"] as? [JSONObject], let session = chats.first?["session_id"] as? String { navigate(scope, session) }
        else if scope != scopeID { request("navigate", ["action": "global"]) }
    }
    func openProject() {
        guard ready, !busy else { return }
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true; panel.canChooseFiles = false; panel.prompt = "Open Project"
        panel.message = "Open a trusted project. OpenKyrozen loads Python plugins from its plugins folder."
        if panel.runModal() == .OK, let url = panel.url { request("navigate", ["action": "project", "path": url.path]) }
    }
    func chooseAttachments() {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = true; panel.prompt = "Attach"
        if panel.runModal() == .OK { stageAttachments(panel.urls) }
    }
    func stageAttachments(_ urls: [URL]) {
        let new = urls.filter { $0.isFileURL && !attachments.contains($0) }
        guard attachments.count + new.count <= 10 else { errorMessage = "Attach up to 10 files per message."; return }
        attachments += new
    }

    func decideApproval(_ allow: Bool, reviewed: JSONObject? = nil) {
        guard let approval, let id = approval["request_id"] as? String,
              (reviewed == nil || reviewed?["request_id"] as? String == id),
              !allow || approval["details_complete"] as? Bool == true else { return }
        request("approval_response", ["request_id": id, "approved": allow])
        closeReview(id)
    }

    func answerPrompt(_ value: String) {
        guard let prompt, let kind = prompt["kind"] as? String else { return }
        self.prompt = nil
        var name = kind
        var args: Any = value
        switch kind {
        case "provider": args = ["provider": value]
        case "api_key": args = ["api_key": value]
        case "model": args = ["model": value]
        case "custom_provider": args = ["action": "input", "value": value]
        case "self_learning": args = ["mode": value, "onboarding": prompt["onboarding"] as? Bool ?? false] as JSONObject
        case "onboarding": name = "onboarding_continue"
        case "permission_jev_key": name = "/permissions"; args = ["mode": "full_jev", "api_key": value]
        case "fast_key": name = "/system-one"; args = ["backend": "jev", "api_key": value]
        case "decision_assist_key": name = "/decision-assist"; args = ["backend": "jev", "api_key": value]
        case "project": openProject(); return
        case "github_auth": startGitHubLogin(prompt); return
        default: break
        }
        request("command", ["name": name, "args": args])
    }

    func answerQuestion(_ value: String) {
        guard let question, let id = question["request_id"] as? String,
              let first = (question["questions"] as? [JSONObject])?.first?["id"] as? String else { return }
        request("question_response", ["question_response": ["request_id": id, "answers": [first: value]] as JSONObject])
    }
    func planAction(_ action: String, _ feedback: String = "", reviewed: JSONObject? = nil) {
        guard let plan = reviewed ?? plan, let id = plan["plan_id"], let version = plan["version"], let fingerprint = plan["fingerprint"] else { return }
        request("plan_action", ["action": action, "plan_id": id, "version": version, "fingerprint": fingerprint, "text": feedback])
    }
    static func errorText(_ value: Any) -> String {
        if let object = value as? JSONObject { return formattedValue(object["detail"] ?? object["error"] ?? object) }
        return formattedValue(value)
    }

    func receive(_ event: JSONObject) {
        guard let type = event["event"] as? String else { return }
        let id = event["request_id"] as? String ?? ""
        if let original = scopedRequests[id], !sessionID.isEmpty, original != sessionID {
            if let callback = callbacks.removeValue(forKey: id) { callback(409, ["detail": "The conversation changed."]) }
            return
        }
        if let remoteSession = event["session_id"] as? String, !remoteSession.isEmpty,
           !sessionID.isEmpty, remoteSession != sessionID, !["ready", "navigation"].contains(type) { return }
        if let scope = event["source_scope_id"] as? String, !scopeID.isEmpty, scope != scopeID { return }

        if (type == "desktop_result" || type == "response" || type == "error"), let callback = callbacks.removeValue(forKey: id) {
            let code = event["status"] as? Int ?? (type == "error" ? 400 : 200)
            callback(code, event["data"] ?? event["error"] ?? event["text"] ?? NSNull())
            return
        }
        switch type {
        case "ready":
            ready = true
            provider = event["provider"] as? String ?? provider
            let main = event["main_model"] as? String ?? ""
            model = main.isEmpty || main == "auto" ? event["model"] as? String ?? model : main
            configured = event["configured"] as? Bool ?? configured
            status = configured ? "Ready" : "Choose a provider"
        case "status":
            status = event["message"] as? String ?? status
            busy = event["busy"] as? Bool ?? busy
            if !busy, pendingSubmission?.id == id { pendingSubmission = nil }
        case "thinking":
            busy = true
            status = "Thinking…"
        case "stream_delta", "response":
            let text = event["text"] as? String ?? ""
            if let row = streamRows[id], let index = entries.firstIndex(where: { $0.id == row }) {
                if type == "response" { entries[index].text = text; streamRows.removeValue(forKey: id) }
                else { entries[index].text += text }
            } else if !text.isEmpty {
                let row = TranscriptEntry(role: "assistant", text: text)
                entries.append(row)
                if type == "stream_delta" { streamRows[id] = row.id }
            }
        case "interaction":
            interaction = event["interaction"] as? JSONObject ?? [:]
            mode = interaction["preference_mode"] as? String ?? mode
            question = interaction["pending_question"] as? JSONObject
            plan = interaction["pending_plan"] as? JSONObject
        case "working_plan", "tasks", "task":
            if let value = event["working_plan"] as? JSONObject { workingPlan = value }
        case "tool_receipt":
            guard let receipt = event["receipt"] as? JSONObject else { return }
            let action = receipt["action"] as? String ?? "Tool"
            let outcome = receipt["success"] as? Bool == true ? "Succeeded" : "Failed"
            let summary = "\(action) · \(outcome)"
            let detail = formattedValue(receipt["result"] ?? receipt["failure"])
            activity.append(detail.isEmpty ? summary : summary + "\n" + detail)
            entries.append(TranscriptEntry(role: "receipt", text: activity.last!))
        case "usage": usage = event
        case "graph_state": graph = event["graph"] as? JSONObject ?? [:]
        case "agents_reset": agents = []
        case "subagent":
            if let agent = event["agent"] as? JSONObject {
                if let run = agent["run_id"] as? String, let index = agents.firstIndex(where: { $0["run_id"] as? String == run }) { agents[index] = agent }
                else { agents.append(agent) }
            }
        case "agent_detail":
            if let text = event["text"] as? String { activity.append(text) }
        case "navigation":
            applyNavigation(event)
        case "prompt":
            // First launch remains usable for opening local projects before choosing a provider.
            if !startupRequest.isEmpty, id == startupRequest, ["api_key", "model"].contains(event["kind"] as? String ?? "") { return }
            if event["kind"] as? String == "approval" {
                var details = event
                if let chunks = event["args_chunks"] as? [String], !chunks.isEmpty { details["args"] = chunks.joined() }
                let review = ApprovalReview(fields: details)
                if let index = reviewIndex(id) { reviews[index] = review } else { reviews.append(review) }
            } else { prompt = event }
        case "approval_detail":
            guard let position = reviewIndex(id) else { return }
            var review = reviews[position]
            guard !review.damaged, let index = event["index"] as? Int, let total = event["total"] as? Int,
                  index == review.next, index < total, review.total == nil || total == review.total,
                  let text = event["text"] as? String else {
                reviews[position].damaged = true
                reviews[position].fields["details_complete"] = false
                errorMessage = "Some approval details were lost. Deny this request and retry."
                return
            }
            review.total = total
            review.fields["args"] = (review.fields["args"] as? String ?? "") + text
            review.next += 1
            reviews[position] = review
        case "approval_detail_complete":
            guard let index = reviewIndex(id), !reviews[index].damaged, reviews[index].total == reviews[index].next else { return }
            reviews[index].fields["details_complete"] = true
        case "approval_closed": closeReview(id)
        case "github_state":
            if let message = (event["github"] as? JSONObject)?["message"] as? String { entries.append(.init(role: "assistant", text: message)) }
        case "error":
            if let rejected = pendingSubmission, rejected.id == id,
               ["invalid_message", "message_too_large", "busy"].contains(event["code"] as? String ?? "") {
                entries.removeAll { $0.id == rejected.row }
                if draft.isEmpty { draft = rejected.draft }
                if attachments.isEmpty { attachments = rejected.files }
                busy = false; pendingSubmission = nil
            }
            errorMessage = event["error"] as? String ?? event["text"] as? String ?? "The runtime could not complete this action."
            if event["code"] as? String == "startup_failed" { resetConnection(errorMessage!) }
        case "exit": ready = false; busy = false
        default: break
        }
    }

    private func reviewIndex(_ id: String) -> Int? {
        reviews.firstIndex { $0.fields["request_id"] as? String == id }
    }
    private func closeReview(_ id: String) {
        if let index = reviewIndex(id) { reviews.remove(at: index) }
    }

    private func applyNavigation(_ event: JSONObject) {
        let scope = event["active_scope_id"] as? String ?? ""
        let session = event["active_session_id"] as? String ?? ""
        let changed = scope != scopeID || session != sessionID
        groups = event["groups"] as? [JSONObject] ?? []
        scopeID = scope
        sessionID = session
        project = event["scope"] as? String == "project" ? event["workspace"] as? String ?? "" : ""
        if changed {
            entries = []
            draft = ""
            attachments = []
            activity = []
            agents = []
            streamRows = [:]
            graph = [:]
            workingPlan = nil
            reviews.removeAll(); pendingSubmission = nil
            question = nil
            plan = nil
            prompt = nil
            speech.stop(); dictating = false
        }
        if event["replace_transcript"] as? Bool == true { activity = []; streamRows = [:] }
        if changed || entries.isEmpty || event["replace_transcript"] as? Bool == true {
            entries = (event["messages"] as? [JSONObject] ?? []).compactMap {
                guard let role = $0["role"] as? String, let text = $0["text"] as? String else { return nil }
                return TranscriptEntry(role: role, text: text)
            }
        }
        defaults.set(scope, forKey: "lastScope")
        defaults.set(project, forKey: "lastProject")
        defaults.set(session, forKey: "lastSession")
    }

    func api(_ method: String, _ path: String, body: JSONObject = [:], query: JSONObject = [:]) async throws -> Any {
        try await operation("desktop_api", ["method": method, "path": path, "body": body, "query": query])
    }

    func operation(_ name: String, _ fields: JSONObject) async throws -> Any {
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Any, Error>) in
            request(name, fields) { status, result in
                if (200..<300).contains(status) { continuation.resume(returning: result) }
                else { continuation.resume(throwing: DesktopFailure(Self.errorText(result))) }
            }
        }
    }
}

extension Notification.Name {
    static let findInTranscript = Notification.Name("OpenKyrozenDesktop.find")
    static let desktopSettings = Notification.Name("OpenKyrozenDesktop.settings")
    static let desktopHistory = Notification.Name("OpenKyrozenDesktop.history")
}
