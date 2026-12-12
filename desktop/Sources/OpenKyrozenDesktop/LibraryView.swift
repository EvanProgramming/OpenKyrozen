import SwiftUI
import UniformTypeIdentifiers

struct LibraryView: View {
    @ObservedObject var store: DesktopStore
    var initialSection: LibrarySection = .tasks
    @Environment(\.dismiss) private var dismiss
    @State private var section: LibrarySection? = .tasks
    var body: some View {
        NavigationSplitView {
            List(LibrarySection.allCases, selection: $section) { item in
                Label(item.rawValue, systemImage: item.symbol).tag(item)
            }.listStyle(.sidebar).navigationSplitViewColumnWidth(min: 165, ideal: 185)
            .navigationTitle("Workspace Tools")
        } detail: {
            if let section {
                Group {
                    if section == .graph { ProjectGraphView(store: store) }
                    else { LibraryOperations(store: store, section: section) }
                }.id(section.rawValue + store.scopeID + store.sessionID)
                .navigationTitle(section.rawValue)
            }
        }
        .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() }.keyboardShortcut(.cancelAction) } }
        .frame(minWidth: 660, idealWidth: 840, minHeight: 440, idealHeight: 580)
        .onAppear { section = initialSection }
        .onReceive(NotificationCenter.default.publisher(for: .desktopHistory)) { _ in section = .history }
    }
}

private struct LibraryOperations: View {
    @ObservedObject var store: DesktopStore
    let section: LibrarySection
    @State private var selected = ""
    @State private var fields: [String: String] = [:]
    @State private var extra = ""
    @State private var result: Any?
    @State private var failure: String?
    @State private var loading = false
    @State private var generation = UUID()
    @State private var confirm = false
    @State private var restoreNode: JSONObject?
    @State private var reviewedHead = ""
    @State private var runDate = Date().addingTimeInterval(3600)
    private var action: LibraryAction { section.actions.first { $0.id == selected } ?? section.actions[0] }

    var body: some View {
        Form {
            Section {
                Picker("Operation", selection: $selected) {
                    ForEach(section.actions) { Text($0.title).tag($0.id) }
                }
                ForEach(action.fields) { field in
                    if field.id != "message" || fields["jobType"] == "chat" { fieldView(field) }
                }
                if section != .history && action.method != "desktop_maintenance" {
                    DisclosureGroup("Additional options") {
                        TextField("Additional JSON fields", text: $extra, axis: .vertical).font(.body.monospaced()).lineLimit(1...6)
                    }
                }
                HStack {
                    if loading { ProgressView().controlSize(.small) }
                    Spacer()
                    Button(action.method == "GET" ? "Show Results" : action.title) {
                        if action.method == "GET" { load() } else { confirm = true }
                    }.disabled(!store.ready || loading)
                }
            }
            if section == .schedules { Text("Jobs run while OpenKyrozen is open. Quitting the app pauses its scheduler.").font(.callout).foregroundStyle(.secondary) }
            if let failure { Label(failure, systemImage: "exclamationmark.triangle").foregroundStyle(.primary).textSelection(.enabled) }
            if let result {
                Section {
                    if section == .history, let history = result as? JSONObject, let nodes = history["nodes"] as? [JSONObject] {
                        if nodes.isEmpty { Text("No history yet.").foregroundStyle(.secondary) }
                        ForEach(Array(nodes.enumerated()), id: \.offset) { _, node in
                            let key = node["id"] as? String ?? ""
                            DisclosureGroup {
                                RecordValues(value: node)
                                if key != history["current_node_id"] as? String && !key.isEmpty {
                                    Button("Restore This Checkpoint…") {
                                        reviewedHead = history["current_node_id"] as? String ?? ""
                                        restoreNode = node
                                    }.disabled(store.busy)
                                }
                            } label: {
                                Label((node["summary"] as? String).flatMap { $0.isEmpty ? nil : $0 } ?? key,
                                      systemImage: key == history["current_node_id"] as? String ? "checkmark.circle.fill" : "clock")
                            }
                        }
                    } else { RecordValues(value: result) }
                } header: {
                    HStack {
                        Text("Results")
                        Spacer()
                        Button("Save JSON…") { save(result) }.buttonStyle(.link)
                    }
                }
            }
        }.formStyle(.grouped)
        .onAppear { selected = section.actions[0].id; if action.method == "GET" { load() } }
        .onChange(of: selected) { old, _ in
            guard !old.isEmpty else { return }
            generation = UUID(); result = nil; failure = nil; fields = [:]; extra = ""; loading = false
            if action.method == "GET" && action.fields.allSatisfy({ !$0.required || !$0.initial.isEmpty }) { load() }
        }
        .confirmationDialog(action.title + "?", isPresented: $confirm) {
            Button(action.title) { load() }
            Button("Cancel", role: .cancel) {}
        } message: { Text("Apply this operation in the selected workspace.") }
        .alert("Restore this checkpoint?", isPresented: Binding(get: { restoreNode != nil }, set: { if !$0 { restoreNode = nil } }), presenting: restoreNode) { node in
            Button("Cancel", role: .cancel) {}
            Button("Restore", role: .destructive) { restore(node) }
        } message: { node in
            Text("Restore the recorded files and conversation at \(node["id"] as? String ?? ""). External actions stay in effect.")
        }
    }

    @ViewBuilder private func fieldView(_ field: LibraryField) -> some View {
        let binding = Binding(get: { fields[field.id] ?? field.initial }, set: { fields[field.id] = $0 })
        switch field.kind {
        case .choice(let choices):
            Picker(field.title, selection: binding) { ForEach(choices, id: \.self) { Text($0.replacingOccurrences(of: "_", with: " ").capitalized).tag($0) } }
        case .date:
            DatePicker(field.title, selection: $runDate)
                .onAppear { binding.wrappedValue = runDate.ISO8601Format() }
                .onChange(of: runDate) { _, date in binding.wrappedValue = date.ISO8601Format() }
        case .folder, .file:
            LabeledContent(field.title) {
                TextField(field.title, text: binding).labelsHidden()
                Button("Choose…") {
                    let panel = NSOpenPanel()
                    if case .folder = field.kind { panel.canChooseDirectories = true; panel.canChooseFiles = false }
                    if panel.runModal() == .OK, let url = panel.url { binding.wrappedValue = url.path }
                }
            }
        case .json:
            VStack(alignment: .leading) {
                TextField(field.title, text: binding, axis: .vertical).font(.body.monospaced()).lineLimit(2...7)
                Button("Open JSON File…") {
                    let panel = NSOpenPanel(); panel.allowedContentTypes = [.json, .plainText]
                    if panel.runModal() == .OK, let url = panel.url {
                        do { binding.wrappedValue = try String(contentsOf: url, encoding: .utf8) }
                        catch { failure = error.localizedDescription }
                    }
                }.buttonStyle(.link)
            }
        case .multiline, .ablations:
            let hint = field.id == "ablation" ? "NAME=COMMAND, one runner per line" : "Arguments accepted by this tool"
            TextField(field.title, text: binding, prompt: Text(hint), axis: .vertical)
                .font(.body.monospaced()).lineLimit(1...6)
        default: TextField(field.title, text: binding)
        }
    }

    private func load() {
        let id = UUID()
        generation = id; loading = true; failure = nil
        let selectedAction = action
        Task { @MainActor in
            defer { if generation == id { loading = false } }
            do {
                let (path, values) = try selectedAction.parameters(fields, session: store.sessionID, advanced: extra)
                let response: Any
                if selectedAction.method == "desktop_maintenance" {
                    response = try await store.operation("desktop_maintenance", values.merging(["action": path, "confirmed": true]) { _, b in b })
                } else if selectedAction.method == "GET" {
                    response = try await store.api("GET", path, query: values)
                } else {
                    let body = path.hasSuffix("/learning/capsules") ? values["capsule"] as? JSONObject ?? values : values
                    let query: JSONObject = path.hasSuffix("/cancel") && path.contains("/agents/") ? ["session_id": store.sessionID] : [:]
                    response = try await store.api(selectedAction.method, path, body: body, query: query)
                }
                if generation == id { result = response }
            } catch { if generation == id { failure = error.localizedDescription } }
        }
    }

    private func restore(_ node: JSONObject) {
        guard let target = node["id"] as? String, !reviewedHead.isEmpty else { return }
        let head = reviewedHead, session = store.sessionID
        Task {
            do {
                let path = "/api/v2/sessions/" + (try LibraryAction.segment(session)) + "/history/" + (try LibraryAction.segment(target)) + "/rollback"
                _ = try await store.api("POST", path, body: ["confirm": "rollback", "expected_head_id": head])
                load()
            } catch { failure = error.localizedDescription }
        }
    }

    private func save(_ result: Any) {
        let panel = NSSavePanel(); panel.allowedContentTypes = [.json]; panel.nameFieldStringValue = action.title + ".json"
        if panel.runModal() == .OK, let url = panel.url {
            do { try formattedValue(result).write(to: url, atomically: true, encoding: .utf8) }
            catch { failure = error.localizedDescription }
        }
    }
}

struct RecordValues: View {
    let value: Any
    @ViewBuilder var body: some View {
        if let object = value as? JSONObject {
            ForEach(object.keys.sorted(), id: \.self) { key in
                let title = key.replacingOccurrences(of: "_", with: " ").capitalized
                let item = object[key] ?? NSNull()
                if let rows = item as? [Any] {
                    if rows.isEmpty { LabeledContent(title, value: "None") }
                    else { DisclosureGroup("\(title) (\(rows.count))") { AnyView(RecordValues(value: rows)) } }
                } else if item is JSONObject {
                    DisclosureGroup(title) { AnyView(RecordValues(value: item)) }
                } else { LabeledContent(title) { Text(formattedValue(item)).textSelection(.enabled) } }
            }
        } else if let list = value as? [Any] {
            ForEach(Array(list.enumerated()), id: \.offset) { i, item in
                if let row = item as? JSONObject {
                    let title = ["title", "name", "description", "key", "summary", "id", "session_id", "run_id"]
                        .compactMap { row[$0] as? String }.first { !$0.isEmpty } ?? "Record \(i + 1)"
                    DisclosureGroup(title) { AnyView(RecordValues(value: row)) }
                } else { Text(formattedValue(item)).textSelection(.enabled) }
            }
        } else { Text(formattedValue(value)).textSelection(.enabled) }
    }
}

private struct ProjectGraphView: View {
    @ObservedObject var store: DesktopStore
    @State private var query = ""
    @State private var left = ""
    @State private var right = ""
    var body: some View {
        Form {
            Section {
                HStack {
                    TextField("Find a file or symbol", text: $query).onSubmit { search() }
                    Button("Search") { search() }
                    Button("Refresh") { store.request("graph_request", ["action": "refresh"]) }
                }
                if let status = store.graph["status"] as? String { LabeledContent("Index", value: status.capitalized) }
                if let message = store.graph["message"] as? String, !message.isEmpty { Text(message).foregroundStyle(.secondary) }
            }
            Section("Connections") {
                TextField("From node ID", text: $left)
                TextField("To node ID", text: $right)
                Button("Find Path") { store.request("graph_request", ["action": "path", "left": left, "right": right]) }.disabled(left.isEmpty || right.isEmpty)
                if let detail = store.graph["detail"] as? String, !detail.isEmpty { Text(detail).textSelection(.enabled) }
            }
            if let mini = store.graph["mini"] as? JSONObject, let nodes = mini["nodes"] as? [JSONObject] {
                Section("Nodes") {
                    ForEach(Array(nodes.enumerated()), id: \.offset) { _, node in
                        let id = node["id"] as? String ?? ""
                        DisclosureGroup(node["label"] as? String ?? id) {
                            RecordValues(value: node)
                            HStack {
                                Button("Neighbors") { store.request("graph_request", ["action": "neighbors", "node_id": id]) }
                                Button("Use as Start") { left = id }; Button("Use as End") { right = id }
                            }
                        }
                    }
                }
                if let edges = mini["edges"] as? [Any], !edges.isEmpty { DisclosureGroup("Relationships") { RecordValues(value: edges) } }
            }
        }.formStyle(.grouped).onAppear { store.request("graph_request", ["action": "snapshot"]) }
    }
    private func search() { store.request("graph_request", ["action": "search", "query": query]) }
}
