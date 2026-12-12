import SwiftUI

struct WorkspaceDecisionSheet: View {
    @ObservedObject var store: DesktopStore

    var body: some View {
        Group {
            if let approval = store.approval {
                ApprovalSheet(approval: approval,
                              workspace: store.project.isEmpty ? "Global workspace" : "Project · " + URL(fileURLWithPath: store.project).lastPathComponent,
                              decide: { store.decideApproval($0, reviewed: approval) })
                    .id("\(approval["request_id"] ?? "")-\(approval["fingerprint"] ?? "")")
            } else if let question = store.question {
                ClarificationSheet(question: question) { action, answers in
                    store.request("question_response", ["question_response": [
                        "request_id": question["request_id"] as? String ?? "", "action": action, "answers": answers
                    ]])
                }
                .id(question["request_id"] as? String)
            } else if let plan = store.plan {
                ProposalSheet(plan: plan, respond: { store.planAction($0, $1, reviewed: plan) })
                    .id("\(plan["plan_id"] ?? "")-\(plan["version"] ?? 0)-\(plan["fingerprint"] ?? "")")
            } else if let prompt = store.prompt {
                ConfigurationPrompt(store: store, prompt: prompt)
                    .id("\(prompt["kind"] ?? "")-\(prompt["field"] ?? "")-\(prompt["request_id"] ?? "")")
            } else {
                ProgressView().controlSize(.small).padding()
            }
        }
        .frame(minWidth: 410, idealWidth: 480, maxWidth: 560)
        .interactiveDismissDisabled(store.approval != nil || store.plan != nil || store.question != nil)
    }
}

private struct DecisionPage<Fields: View, Actions: View>: View {
    let title: String
    let icon: String
    @ViewBuilder var fields: () -> Fields
    @ViewBuilder var actions: () -> Actions

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Label(title, systemImage: icon)
                .font(.title2.weight(.semibold)).labelStyle(.titleAndIcon)
                .padding(.horizontal, 24).padding(.top, 23).padding(.bottom, 11)
                .accessibilityAddTraits(.isHeader)
            ScrollView {
                VStack(alignment: .leading, spacing: 14) { fields() }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 24).padding(.vertical, 8)
            }
            .scrollBounceBehavior(.basedOnSize)
            .frame(minHeight: 65, maxHeight: 350)
            .fixedSize(horizontal: false, vertical: true)
            Divider().padding(.top, 12)
            HStack(spacing: 9) { actions() }
                .controlSize(.regular).padding(.horizontal, 20).padding(.vertical, 14)
        }
    }
}

private struct ApprovalSheet: View {
    let approval: [String: Any]
    let workspace: String
    let decide: (Bool) -> Void

    var body: some View {
        let complete = approval["details_complete"] as? Bool ?? false
        DecisionPage(title: "Approve this action?", icon: "hand.raised") {
            Label(workspace, systemImage: "folder").font(.subheadline).foregroundStyle(.secondary)
            Text(approval["message"] as? String ?? "OpenKyrozen needs your approval to continue.")
            Text(approval["action"] as? String ?? "Tool action")
                .font(.headline).textSelection(.enabled)
            let details = approvalDetails
            if !details.isEmpty {
                Text(verbatim: details)
                    .accessibilityIdentifier("workspace.approval.details")
                    .font(.system(.callout, design: .monospaced)).textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10).background(.quaternary, in: RoundedRectangle(cornerRadius: 7))
            }
            if !complete { HStack { ProgressView().controlSize(.small); Text("Receiving action details…") } }
        } actions: {
            Spacer()
            Button("Deny") { decide(false) }.keyboardShortcut(.cancelAction)
            Button("Allow Once") { decide(true) }
                .buttonStyle(.borderedProminent).disabled(!complete)
                .accessibilityIdentifier("workspace.approval.allow")
        }
    }

    private var approvalDetails: String {
        if let operation = approval["operation"] as? [String: Any] { return WorkspaceFormatting.json(operation) }
        if let chunks = approval["args_chunks"] as? [String], !chunks.isEmpty { return chunks.joined() }
        return approval["args"] as? String ?? ""
    }
}

private struct ClarificationSheet: View {
    let question: [String: Any]
    let respond: (String, [String: String]) -> Void
    @State private var answers: [String: String] = [:]
    @State private var freeform: [String: String] = [:]
    private var questions: [[String: Any]] { question["questions"] as? [[String: Any]] ?? [] }
    private var resolved: [String: String] {
        var result = answers
        for (key, value) in freeform where answers[key] == "__custom__" {
            result[key] = value.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        return result
    }

    var body: some View {
        DecisionPage(title: "A question for you", icon: "bubble.left.and.text.bubble.right") {
            ForEach(Array(questions.enumerated()), id: \.offset) { item in
                let entry = item.element
                let key = entry["id"] as? String ?? String(item.offset)
                VStack(alignment: .leading, spacing: 8) {
                    Text(entry["prompt"] as? String ?? entry["header"] as? String ?? "Question")
                        .font(.headline)
                    let choices = entry["choices"] as? [[String: Any]] ?? []
                    ForEach(Array(choices.enumerated()), id: \.offset) { choiceItem in
                        let choice = choiceItem.element
                        let id = choice["id"] as? String ?? String(choiceItem.offset)
                        Button {
                            answers[key] = id
                        } label: {
                            HStack(alignment: .top, spacing: 7) {
                                Image(systemName: answers[key] == id ? "largecircle.fill.circle" : "circle")
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(choice["label"] as? String ?? id)
                                    if let description = choice["description"] as? String, !description.isEmpty {
                                        Text(description).foregroundStyle(.secondary).font(.caption)
                                    }
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityAddTraits(answers[key] == id ? .isSelected : [])
                    }
                    TextField("Your own answer", text: Binding(
                        get: { freeform[key] ?? "" },
                        set: { freeform[key] = $0; answers[key] = "__custom__" }
                    ), axis: .vertical).textFieldStyle(.roundedBorder)
                }
            }
        } actions: {
            Button("Cancel") { respond("cancel", [:]) }.keyboardShortcut(.cancelAction)
            Spacer()
            Button("Skip") { respond("skip", [:]) }
            Button("Send Answers") { respond("answer", resolved) }
                .buttonStyle(.borderedProminent)
                .disabled(questions.isEmpty || resolved.count != questions.count || resolved.values.contains { $0 == "__custom__" || $0.isEmpty })
        }
    }
}

private struct ProposalSheet: View {
    let plan: [String: Any]
    let respond: (String, String) -> Void
    @State private var revising = false
    @State private var feedback = ""
    var body: some View {
        DecisionPage(title: "Review plan", icon: "list.bullet.clipboard") {
            Text(plan["title"] as? String ?? "Proposed plan").font(.headline)
            if let summary = plan["summary"] as? String { Text(summary).textSelection(.enabled) }
            ForEach(Array((plan["steps"] as? [[String: Any]] ?? []).enumerated()), id: \.offset) { item in
                let step = item.element
                VStack(alignment: .leading, spacing: 4) {
                    Text("\(item.offset + 1). \(step["title"] as? String ?? "Step")").font(.headline)
                    if let description = step["description"] as? String { Text(description) }
                    ForEach(Array((step["acceptance"] as? [String] ?? []).enumerated()), id: \.offset) { criterion in
                        Label(criterion.element, systemImage: "checkmark").font(.callout).foregroundStyle(.secondary)
                    }
                }
                .textSelection(.enabled)
            }
            if let assumptions = plan["assumptions"] as? [String], !assumptions.isEmpty {
                Text("Assumptions").font(.headline)
                Text(assumptions.joined(separator: "\n")).textSelection(.enabled)
            }
            DisclosureGroup("Plan details and scope") {
                Text(verbatim: WorkspaceFormatting.json(plan)).font(.system(.caption, design: .monospaced)).textSelection(.enabled)
            }
            if revising {
                TextField("What should change?", text: $feedback, axis: .vertical)
                    .textFieldStyle(.roundedBorder).lineLimit(2...5)
            }
        } actions: {
            Button("Cancel Plan") { respond("cancel", "") }
            Spacer()
            if revising {
                Button("Back") { revising = false }
                Button("Send Revision") { respond("revise", feedback) }
                    .buttonStyle(.borderedProminent).disabled(feedback.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            } else {
                Button("Request Changes") { revising = true }
                Button("Accept Plan") { respond("accept", "") }.buttonStyle(.borderedProminent)
            }
        }
    }
}

struct ConfigurationPrompt: View {
    @ObservedObject var store: DesktopStore
    let prompt: [String: Any]
    @State private var value: String
    @State private var toggles: [String: Bool] = [:]
    private var kind: String { prompt["kind"] as? String ?? "" }
    init(store: DesktopStore, prompt: [String: Any]) {
        self.store = store
        self.prompt = prompt
        _value = State(initialValue: Self.initialValue(for: prompt))
    }
    private var isSecret: Bool { Self.usesSecureInput(prompt) }
    static func usesSecureInput(_ prompt: [String: Any]) -> Bool {
        prompt["field"] as? String == "api_key" || prompt["masked"] as? Bool == true ||
        prompt["secret"] as? Bool == true ||
        ["api_key", "fast_key", "decision_assist_key", "permission_jev_key"].contains(prompt["kind"] as? String ?? "")
    }
    static func initialValue(for prompt: [String: Any]) -> String {
        switch prompt["kind"] as? String {
        case "self_learning":
            let mode = (prompt["runtime"] as? [String: Any])?["mode"] as? String
            return mode == "remote" ? "remote" : "local"
        case "mode": return prompt["selected"] as? String ?? "auto"
        case "provider":
            let names = (prompt["providers"] as? [[String: Any]] ?? []).compactMap { $0["name"] as? String }
            if let current = prompt["current"] as? String, names.contains(current) { return current }
            return names.first ?? ""
        default: return usesSecureInput(prompt) ? "" : prompt["current"] as? String ?? ""
        }
    }
    private var title: String {
        switch kind {
        case "onboarding": return "Set up OpenKyrozen"
        case "api_key", "fast_key", "permission_jev_key", "decision_assist_key": return "Provider credential"
        case "provider": return "Choose a provider"
        case "model": return "Choose a model"
        case "custom_provider": return "Custom provider"
        case "mode": return "Interaction mode"
        case "self_learning": return "Self-learning"
        case "github_auth": return "Connect GitHub"
        case "sessions": return "Conversations"
        case "project": return "Open a project"
        case "agents": return "Delegated agents"
        case "graph": return "Project graph"
        default: return kind.replacingOccurrences(of: "_", with: " ").capitalized
        }
    }
    var body: some View {
        DecisionPage(title: title, icon: isSecret ? "key" : "slider.horizontal.3") {
            if let message = prompt["message"] as? String { Text(message).foregroundStyle(.secondary) }
            switch kind {
            case "onboarding":
                Text("Choose a model provider and decide how OpenKyrozen learns from your work.")
            case "provider":
                Picker("Provider", selection: $value) {
                    ForEach(Array((prompt["providers"] as? [[String: Any]] ?? []).enumerated()), id: \.offset) { item in
                        let name = item.element["name"] as? String ?? ""
                        Text(item.element["display_name"] as? String ?? name).tag(name)
                    }
                }
            case "mode", "self_learning":
                Picker(kind == "mode" ? "Mode" : "Learning provider", selection: $value) {
                    ForEach(kind == "mode" ? ["auto", "ask", "plan", "agent"] : ["local", "remote"], id: \.self) {
                        Text($0.capitalized).tag($0)
                    }
                }
                if kind == "self_learning" {
                    if let cost = prompt["cost_source"] as? String { Text(cost).font(.callout).foregroundStyle(.secondary) }
                    DisclosureGroup("Learning features") {
                        ForEach(Array((prompt["features"] as? [[String: Any]] ?? []).enumerated()), id: \.offset) { item in
                            let feature = item.element
                            let name = feature["name"] as? String ?? ""
                            Toggle(isOn: Binding(get: { toggles[name] ?? (feature["enabled"] as? Bool ?? false) }, set: { enabled in
                                toggles[name] = enabled
                                store.request("command", ["name": "self_learning", "args": ["feature": name, "enabled": enabled]])
                            })) {
                                Text(feature["description"] as? String ?? name)
                            }
                        }
                    }
                }
            case "sessions": Text("Select a chat in the conversation sidebar.")
            case "project": Text("Choose a project folder to use for this conversation.")
            case "graph", "agents": Text("Open the library to inspect this workspace.")
            case "github_auth": Text("Continue with the GitHub sign-in flow for \(prompt["hostname"] as? String ?? "github.com").")
            default:
                if isSecret { SecureField("API key", text: $value).textFieldStyle(.roundedBorder) }
                else {
                    TextField(kind == "model" ? "Model name" : "Value", text: $value).textFieldStyle(.roundedBorder)
                    if let choices = prompt["choices"] as? [String], !choices.isEmpty {
                        Menu("Installed models") {
                            ForEach(choices, id: \.self) { choice in Button(choice) { value = choice } }
                        }
                    }
                }
            }
        } actions: {
            if kind == "api_key" {
                Button("Change Provider") { store.prompt = nil; store.command("/provider") }
            }
            Spacer()
            Button("Close") { store.prompt = nil }.keyboardShortcut(.cancelAction)
            if kind != "sessions" {
                Button(actionLabel) { submit() }.buttonStyle(.borderedProminent)
                    .disabled(((kind == "provider" || kind == "model" || (isSecret && kind != "custom_provider")) && value.isEmpty) ||
                              (kind == "self_learning" && !["local", "remote"].contains(value)))
            }
        }
    }
    private var actionLabel: String {
        switch kind {
        case "project": return "Choose Folder…"
        case "graph", "agents": return "Open Library"
        case "onboarding", "github_auth", "custom_provider": return "Continue"
        default: return "Save"
        }
    }
    private func submit() {
        switch kind {
        case "project": store.prompt = nil; store.openProject()
        case "graph", "agents": store.prompt = nil; store.showLibrary = true
        default: store.answerPrompt(value)
        }
    }
}
