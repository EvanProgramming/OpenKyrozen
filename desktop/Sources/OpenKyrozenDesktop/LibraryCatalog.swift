import Foundation

enum LibrarySection: String, CaseIterable, Identifiable {
    case history = "History", tasks = "Tasks", agents = "Agents", schedules = "Schedules", graph = "Project Graph"
    case memory = "Memory", learning = "Learning", skills = "Skills", usage = "Usage", integrations = "Integrations", maintenance = "Maintenance"
    var id: Self { self }
    var symbol: String {
        switch self {
        case .history: "clock.arrow.circlepath"
        case .tasks: "checklist"
        case .agents: "person.2"
        case .schedules: "calendar"
        case .graph: "point.3.connected.trianglepath.dotted"
        case .memory: "archivebox"
        case .learning: "books.vertical"
        case .skills: "puzzlepiece.extension"
        case .usage: "chart.bar"
        case .integrations: "cable.connector"
        case .maintenance: "wrench.and.screwdriver"
        }
    }
}

struct LibraryField: Identifiable {
    enum Kind { case text, multiline, number, seconds, ablations, json, file, folder, date, choice([String]) }
    let id: String
    let title: String
    let kind: Kind
    let initial: String
    let required: Bool
    init(_ id: String, _ title: String, _ kind: Kind = .text, _ initial: String = "", optional: Bool = false) {
        self.id = id; self.title = title; self.kind = kind; self.initial = initial; self.required = !optional
    }
}

struct LibraryAction: Identifiable {
    let title: String
    let method: String
    let path: String
    let fields: [LibraryField]
    let initial: JSONObject
    var id: String { title }

    init(_ title: String, _ method: String, _ path: String, _ fields: [LibraryField] = [], initial: JSONObject = [:]) {
        self.title = title; self.method = method; self.path = path; self.fields = fields; self.initial = initial
    }

    static func segment(_ input: String) throws -> String {
        guard !input.isEmpty, input != ".", input != "..", !input.contains("/"),
              let encoded = input.addingPercentEncoding(withAllowedCharacters: .alphanumerics.union(CharacterSet(charactersIn: "-_.~:"))) else {
            throw DesktopFailure("Enter a valid record ID.")
        }
        return encoded
    }

    func parameters(_ input: [String: String], session: String, advanced: String) throws -> (String, JSONObject) {
        var target = path
        var values = initial
        let extra = advanced.trimmingCharacters(in: .whitespacesAndNewlines)
        if !extra.isEmpty {
            guard let decoded = try JSONSerialization.jsonObject(with: Data(extra.utf8)) as? JSONObject else {
                throw DesktopFailure("Additional options must be a JSON object.")
            }
            values.merge(decoded) { _, new in new }
        }
        for field in fields {
            let raw = input[field.id] ?? field.initial
            let value = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            if value.isEmpty {
                if field.required { throw DesktopFailure("Enter \(field.title.lowercased()).") }
                continue
            }
            if target.contains("{\(field.id)}") {
                target = target.replacingOccurrences(of: "{\(field.id)}", with: try Self.segment(value))
            } else {
                switch field.kind {
                case .number:
                    guard let number = Int(value) else { throw DesktopFailure("Enter a whole number for \(field.title.lowercased()).") }
                    values[field.id] = number
                case .multiline: values[field.id] = raw
                case .seconds:
                    guard let seconds = Double(value), seconds.isFinite, seconds > 0 else {
                        throw DesktopFailure("Enter a timeout greater than zero.")
                    }
                    values[field.id] = seconds
                case .ablations:
                    let lines = value.split(whereSeparator: \.isNewline).map { $0.trimmingCharacters(in: .whitespaces) }
                    for line in lines where !line.isEmpty {
                        let parts = line.split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
                        guard parts.count == 2, parts.allSatisfy({ !$0.trimmingCharacters(in: .whitespaces).isEmpty }) else {
                            throw DesktopFailure("Enter each ablation runner as NAME=COMMAND on its own line.")
                        }
                    }
                    values[field.id] = lines.filter { !$0.isEmpty }
                case .json: values[field.id] = try JSONSerialization.jsonObject(with: Data(value.utf8), options: [.fragmentsAllowed])
                default: values[field.id] = value
                }
            }
        }
        if target.contains("{session}") { target = target.replacingOccurrences(of: "{session}", with: try Self.segment(session)) }
        if values["session_id"] as? String == "{session}" { values["session_id"] = session }
        if path == "/api/v2/schedules", method == "POST", let kind = values.removeValue(forKey: "jobType") as? String {
            var payload = values["payload"] as? JSONObject ?? [:]
            payload["type"] = kind
            let message = values.removeValue(forKey: "message") as? String
            if kind == "chat" {
                guard let message, !message.isEmpty else { throw DesktopFailure("Enter the message to send on this schedule.") }
                payload["message"] = message; payload["session_id"] = session
            }
            values["payload"] = payload
        }
        return (target, values)
    }
}

extension LibrarySection {
    var actions: [LibraryAction] {
        let id = LibraryField("id", "Record ID")
        let session: JSONObject = ["session_id": "{session}"]
        let agent = "/api/v2/agents"
        let learning = "/api/v2/learning"
        let memory = "/api/v2/memory"
        let privacy: [LibraryField] = [.init("speaker", "Speaker", optional: true), .init("audience", "Audience", optional: true), .init("channel", "Channel", optional: true)]
        let job: [LibraryField] = [
            .init("jobType", "Run", .choice(["task_worker", "learning_cycle", "chat"]), "task_worker"),
            .init("message", "Message", optional: true),
        ]
        switch self {
        case .history: return [.init("Conversation history", "GET", "/api/v2/sessions/{session}/history")]
        case .tasks: return [
            .init("Conversation tasks", "GET", "/api/v2/tasks", initial: session),
            .init("Create task", "POST", "/api/v2/tasks", [
                .init("description", "What needs to be done?"), .init("action", "Tool name"),
                .init("args", "Tool arguments", .multiline, optional: true), .init("priority", "Priority", .number, "0"),
            ], initial: ["session_id": "{session}", "args": ""]),
            .init("Resume task", "POST", "/api/v2/tasks/{id}/resume", [id])]
        case .agents: return [
            .init("Runs", "GET", agent + "/runs", initial: session), .init("Profiles", "GET", agent),
            .init("Run details", "GET", agent + "/runs/{id}", [id], initial: session),
            .init("Start agent", "POST", agent + "/run", [.init("profile", "Profile"), .init("task", "Assignment")], initial: session),
            .init("Cancel run", "POST", agent + "/runs/{id}/cancel", [id], initial: session)]
        case .schedules: return [
            .init("Scheduled jobs", "GET", "/api/v2/schedules"),
            .init("Schedule recurring job", "POST", "/api/v2/schedules", [.init("name", "Name"), .init("interval_seconds", "Interval in seconds", .number, "3600")] + job),
            .init("Schedule once", "POST", "/api/v2/schedules", [.init("name", "Name"), .init("run_at", "Run at", .date)] + job),
            .init("Disable schedule", "POST", "/api/v2/schedules/{id}/disable", [id])]
        case .memory: return [
            .init("Claims", "GET", memory + "/claims", privacy), .init("Search memory", "GET", memory, [.init("q", "Search text", optional: true)] + privacy, initial: session),
            .init("Claim provenance", "GET", memory + "/claims/{id}", [id] + privacy),
            .init("Add claim", "POST", memory + "/claims", [.init("key", "Key"), .init("value", "Value")]),
            .init("Forget claim", "DELETE", memory + "/claims/{id}", [id])]
        case .skills: return [
            .init("Installed skills", "GET", "/api/v2/skills"), .init("Install skill", "POST", "/api/v2/skills/install", [.init("path", "Skill folder", .folder)]),
            .init("Activate skill", "POST", "/api/v2/skills/{id}/activate", [id]), .init("Roll back skill", "POST", "/api/v2/skills/{id}/rollback", [id])]
        case .learning: return [
            .init("Proposals", "GET", learning), .init("Evidence", "GET", learning + "/{id}/evidence", [id]),
            .init("Features", "GET", learning + "/features"), .init("Metrics", "GET", learning + "/metrics"), .init("Constitution", "GET", learning + "/constitution"),
            .init("Set learning provider", "POST", learning + "/provider", [.init("mode", "Provider", .choice(["remote", "local"]), "remote")]),
            .init("Record replay", "POST", learning + "/{id}/replay", [id, .init("candidate", "Candidate evidence", .json), .init("predecessor", "Predecessor evidence", .json)]),
            .init("Record omission", "POST", learning + "/{id}/omission", [id, .init("with_item", "With item", .json), .init("without_item", "Without item", .json)]),
            .init("Export capsule", "GET", learning + "/{id}/capsule", [id]), .init("Import capsule", "POST", learning + "/capsules", [.init("capsule", "Capsule", .json)]),
            .init("Retire proposal", "POST", learning + "/{id}/retire", [id]), .init("Restore proposal", "POST", learning + "/{id}/restore", [id]),
            .init("Roll back proposal", "POST", learning + "/{id}/rollback", [id])]
        case .usage: return [
            .init("Usage totals", "GET", "/api/cost", [.init("scope", "Scope", .choice(["workspace", "session", "installation"]), "workspace")], initial: session),
            .init("Reset reporting window", "POST", "/api/cost/reset", [.init("scope", "Scope", .choice(["workspace", "session"]), "workspace")], initial: ["confirm": "reset-cost", "session_id": "{session}"]),
            .init("Audit events", "GET", "/api/v2/events", [.init("event_type", "Event type", optional: true)], initial: session)]
        case .integrations: return [
            .init("Webhooks", "GET", "/api/webhooks"), .init("Register webhook", "POST", "/api/webhooks/register", [.init("url", "Public HTTPS destination"), .init("events", "Events", .json, "[\"chat.completed\"]")]),
            .init("Test webhooks", "POST", "/api/webhooks/test"), .init("Runtime health", "GET", "/api/health"),
            .init("Decision Assist", "GET", "/api/v2/decision-assist"), .init("System One", "GET", "/api/v2/system-one/diagnostics")]
        case .maintenance: return [
            .init("Import legacy memory", "desktop_maintenance", "migrate", [.init("source", "V1 Chroma folder", .folder)]),
            .init("Run learning benchmark", "desktop_maintenance", "benchmark", [
                .init("cases", "Cases file", .file), .init("clean_runner", "Clean runner"), .init("evolved_runner", "Evolved runner"),
                .init("timeout", "Timeout in seconds", .seconds, "300"),
                .init("ablation", "Ablation runners", .ablations, optional: true),
            ])]
        case .graph: return []
        }
    }
}

enum DesktopCommands {
    static let names = [
        "/mode", "/ask", "/plan", "/question", "/agent", "/permissions", "/agents", "/cancel",
        "/new", "/project", "/sessions", "/session", "/system-one", "/fast", "/decision-assist",
        "/attach", "/graph", "/github", "/skills", "/ponytail", "/provider", "/custom-provider",
        "/api_key", "/learn", "/tasks", "/history", "/rollback", "/self-learning", "/learning",
        "/memory", "/forget", "/settings", "/update", "/model", "/quit",
    ]
}
