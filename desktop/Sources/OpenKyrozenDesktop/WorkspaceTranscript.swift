import AppKit
import SwiftUI

struct WorkspaceTranscript: View {
    let entries: [TranscriptEntry]
    let speak: (String) -> Void
    @State private var following = true
    @State private var scroll = ScrollPosition(edge: .bottom)
    @State private var showFind = false
    @State private var query = ""
    @State private var matchIndex = 0
    @FocusState private var isFinding: Bool
    private var matches: [UUID] {
        guard showFind && !query.isEmpty else { return [] }
        return entries.filter { $0.text.localizedCaseInsensitiveContains(query) }.map(\.id)
    }
    private func reveal(_ index: Int) {
        let ids = matches
        guard !ids.isEmpty else { return }
        matchIndex = (index % ids.count + ids.count) % ids.count
        scroll.scrollTo(id: ids[matchIndex], anchor: .center)
    }

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 24) {
                ForEach(entries) { entry in
                    TranscriptMessage(entry: entry, speak: speak)
                        .overlay(alignment: .leading) {
                            if !query.isEmpty, showFind, matches.indices.contains(matchIndex), matches[matchIndex] == entry.id {
                                Rectangle().fill(.tint).frame(width: 3).offset(x: -10)
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: entry.role == "user" ? .trailing : .leading)
                }
            }
            .scrollTargetLayout()
            .frame(maxWidth: 720).frame(maxWidth: .infinity)
            .padding(.horizontal, 34).padding(.vertical, 24)
        }
        .scrollPosition($scroll)
        .defaultScrollAnchor(.bottom, for: .initialOffset)
        .onScrollGeometryChange(for: Bool.self) { geo in
            geo.contentSize.height - geo.visibleRect.maxY < 45
        } action: { _, atEnd in following = atEnd }
        .onChange(of: entries.last?.text) {
            if following && !showFind { scroll.scrollTo(edge: .bottom) }
        }
        .onChange(of: entries.count) {
            if !showFind && (following || entries.last?.role == "user") { scroll.scrollTo(edge: .bottom) }
        }
        .safeAreaInset(edge: .top, spacing: 0) {
            if showFind {
                HStack {
                    Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                    TextField("Find in conversation", text: $query).textFieldStyle(.plain)
                        .focused($isFinding).onSubmit { reveal(matchIndex + 1) }
                    if !query.isEmpty {
                        Text(matches.isEmpty ? "No matches" : "\(min(matchIndex + 1, matches.count)) of \(matches.count)")
                            .font(.caption).foregroundStyle(.secondary)
                    }
                    Button("Previous match", systemImage: "chevron.up") { reveal(matchIndex - 1) }.labelStyle(.iconOnly).disabled(matches.isEmpty)
                    Button("Next match", systemImage: "chevron.down") { reveal(matchIndex + 1) }.labelStyle(.iconOnly).disabled(matches.isEmpty)
                    Button("Done") { showFind = false; query = "" }.keyboardShortcut(.cancelAction)
                }.padding(10).background(.bar)
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .findInTranscript)) { _ in
            showFind = true
            DispatchQueue.main.async { isFinding = true }
        }
        .onChange(of: query) { matchIndex = 0; reveal(0) }
        .overlay(alignment: .bottomTrailing) {
            if !following {
                Button("Latest message", systemImage: "arrow.down") { scroll.scrollTo(edge: .bottom) }
                    .padding(.trailing, 30).padding(.bottom, 5)
            }
        }
    }
}

private struct TranscriptMessage: View {
    let entry: TranscriptEntry
    let speak: (String) -> Void

    var body: some View {
        let isUser = entry.role == "user"
        let isAssistant = entry.role == "assistant"
        VStack(alignment: .leading, spacing: 8) {
            if !isUser {
                HStack(spacing: 6) {
                    if isAssistant { WorkspaceMark(size: 16) }
                    else { Image(systemName: entry.role == "error" ? "exclamationmark.triangle" : "info.circle") }
                    Text(isAssistant ? "OpenKyrozen" : entry.role.capitalized).font(.subheadline.weight(.semibold))
                }
                .foregroundStyle(isAssistant ? Color.primary : Color.secondary)
            }
            if isAssistant {
                WorkspaceFormattedText(text: entry.text)
            } else {
                Text(entry.text)
                    .accessibilityIdentifier("workspace.transcript.message")
                    .font(.body).lineSpacing(3)
                    .padding(.horizontal, isUser ? 14 : 0).padding(.vertical, isUser ? 10 : 0)
                    .background {
                        if isUser {
                            RoundedRectangle(cornerRadius: 15, style: .continuous).fill(.quaternary.opacity(0.65))
                        }
                    }
            }
        }
        .textSelection(.enabled)
        .accessibilityElement(children: .contain)
        .contextMenu {
            Button("Copy", systemImage: "doc.on.doc") { WorkspaceFormatting.copy(entry.text) }
            if isAssistant { Button("Read Aloud", systemImage: "speaker.wave.2") { speak(entry.text) } }
        }
    }
}

private struct WorkspaceFormattedText: View {
    let text: String

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ForEach(Array(blocks.enumerated()), id: \.offset) { item in
                let block = item.element
                if block.isCode {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack {
                            Text(block.language.isEmpty ? "Code" : block.language)
                                .font(.caption).foregroundStyle(.secondary)
                            Spacer()
                            Button("Copy Code", systemImage: "doc.on.doc") { WorkspaceFormatting.copy(block.body) }
                                .buttonStyle(.plain).labelStyle(.iconOnly).help("Copy code")
                        }
                        Divider()
                        ScrollView(.horizontal) {
                            Text(verbatim: block.body).font(.system(.callout, design: .monospaced))
                                .fixedSize(horizontal: true, vertical: false)
                        }
                    }
                    .padding(11).background(.quaternary.opacity(0.55), in: RoundedRectangle(cornerRadius: 9))
                } else {
                    Text((try? AttributedString(markdown: block.body, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(block.body))
                        .font(.body).lineSpacing(4)
                        .accessibilityIdentifier("workspace.transcript.message")
                }
            }
        }
        .environment(\.openURL, OpenURLAction { url in
            ["https", "http", "mailto"].contains(url.scheme?.lowercased() ?? "") ? .systemAction : .discarded
        })
    }

    private struct Block {
        var isCode: Bool
        var language: String
        var body: String
    }

    private var blocks: [Block] {
        var result: [Block] = []
        var lines: [String] = []
        var code = false
        var language = ""
        func flush() {
            let text = lines.joined(separator: "\n").trimmingCharacters(in: .newlines)
            if !text.isEmpty { result.append(Block(isCode: code, language: language, body: text)) }
            lines.removeAll(keepingCapacity: true)
        }
        for line in text.components(separatedBy: .newlines) {
            if line.hasPrefix("```") {
                flush()
                code.toggle()
                language = code ? String(line.dropFirst(3)).trimmingCharacters(in: .whitespaces) : ""
            } else { lines.append(line) }
        }
        flush()
        return result
    }
}

enum WorkspaceFormatting {
    static func copy(_ value: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(value, forType: .string)
    }

    static func json(_ value: Any?) -> String {
        guard let value, JSONSerialization.isValidJSONObject(value),
              let data = try? JSONSerialization.data(withJSONObject: value, options: [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes])
        else { return "" }
        return String(decoding: data, as: UTF8.self)
    }
}

struct WorkspaceActivity: View {
    @ObservedObject var store: DesktopStore
    @State private var selectedTask: TaskSelection?
    private struct TaskSelection: Identifiable {
        let id: String
        let title: String
    }

    var body: some View {
        List {
            if let plan = store.workingPlan {
                Section("Working plan") {
                    ForEach(Array((plan["tasks"] as? [[String: Any]] ?? []).enumerated()), id: \.offset) { item in
                        let task = item.element
                        Button {
                            if let id = task["id"] as? String { selectedTask = TaskSelection(id: id, title: task["description"] as? String ?? "Task") }
                        } label: {
                            VStack(alignment: .leading, spacing: 3) {
                                Text(task["description"] as? String ?? "Task")
                                Text(task["status"] as? String ?? "").foregroundStyle(.secondary).font(.caption)
                            }
                        }.buttonStyle(.plain)
                    }
                }
            }
            if !store.agents.isEmpty {
                Section("Agents") {
                    ForEach(Array(store.agents.enumerated()), id: \.offset) { item in
                        let agent = item.element
                        VStack(alignment: .leading, spacing: 4) {
                            Label(agent["name"] as? String ?? "Agent", systemImage: "person.crop.square")
                            Text([agent["profile"], agent["status"]].compactMap { $0 as? String }.joined(separator: " · "))
                                .font(.caption).foregroundStyle(.secondary)
                            if let objective = (agent["assignment"] as? [String: Any])?["objective"] as? String {
                                Text(objective).font(.callout).textSelection(.enabled)
                            }
                        }
                    }
                }
            }
            Section("Activity") {
                if store.activity.isEmpty {
                    Text("Tool actions and run updates appear here.").font(.callout).foregroundStyle(.secondary)
                }
                ForEach(Array(store.activity.enumerated().reversed()), id: \.offset) { item in
                    Text(item.element).font(.callout).textSelection(.enabled)
                }
            }
        }
        .listStyle(.inset)
        .accessibilityLabel("Conversation activity")
        .sheet(item: $selectedTask) { task in
            TaskEvidenceView(store: store, id: task.id, title: task.title)
        }
    }
}

private struct TaskEvidenceView: View {
    @ObservedObject var store: DesktopStore
    let id: String
    let title: String
    @State private var record: JSONObject?
    @State private var failure: String?
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(title).font(.title2.weight(.semibold)).textSelection(.enabled)
            if let record { Form { RecordValues(value: record) }.formStyle(.grouped) }
            else if let failure { Text(failure).textSelection(.enabled) }
            else { ProgressView() }
            HStack { Spacer(); Button("Done") { dismiss() }.keyboardShortcut(.cancelAction) }
        }.padding(20).frame(minWidth: 450, minHeight: 300)
        .task {
            do {
                let reply = try await store.api("GET", "/api/v2/tasks", query: ["session_id": store.sessionID]) as? JSONObject
                record = (reply?["tasks"] as? [JSONObject])?.first { $0["id"] as? String == id }
                if record == nil { failure = "This task record is unavailable in the current conversation." }
            } catch { failure = error.localizedDescription }
        }
    }
}
