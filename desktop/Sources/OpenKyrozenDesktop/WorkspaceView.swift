import AppKit
import SwiftUI

/// A chat and its decisions always belong to the selected backend workspace.
struct WorkspaceView: View {
    @ObservedObject var store: DesktopStore
    @State private var showInspector = false
    @State private var search = ""
    @State private var deletion: WorkspaceDeletion?
    @FocusState private var editingDraft: Bool

    var body: some View {
        NavigationSplitView {
            sidebar.navigationSplitViewColumnWidth(min: 205, ideal: 242, max: 340)
        } detail: {
            VStack(spacing: 0) {
                if store.entries.isEmpty {
                    welcome
                } else {
                    WorkspaceTranscript(entries: store.entries, speak: store.speak)
                }
                composer
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color(nsColor: .textBackgroundColor))
            .navigationTitle(conversationTitle)
            .navigationSubtitle(workspaceName)
            .toolbar {
                ToolbarItem(placement: .primaryAction) {
                    Button { showInspector.toggle() } label: {
                        Label("Activity", systemImage: "sidebar.trailing")
                    }
                    .accessibilityIdentifier("workspace.activity.toggle")
                    .help("Show conversation activity")
                    .accessibilityValue(showInspector ? "Shown" : "Hidden")
                }
            }
            .inspector(isPresented: $showInspector) {
                WorkspaceActivity(store: store)
                    .inspectorColumnWidth(min: 240, ideal: 280, max: 340)
            }
        }
        .navigationSplitViewStyle(.balanced)
        .sheet(isPresented: decisionBinding) { WorkspaceDecisionSheet(store: store) }
        .alert(item: $deletion) { item in
            Alert(title: Text(item.isProject ? "Move “\(item.name)” to Trash?" : "Delete “\(item.name)”?"),
                  message: Text(item.isProject
                    ? "The project folder at \(item.path) will move to the Trash. OpenKyrozen will delete this project’s chats and saved state."
                    : "This conversation and its saved history will be deleted."),
                  primaryButton: .destructive(Text(item.isProject ? "Move to Trash" : "Delete")) {
                      store.request("navigate", ["action": item.isProject ? "delete_project" : "delete_chat",
                                                "scope_id": item.scope, "session_id": item.session, "confirmed": true])
                  }, secondaryButton: .cancel())
        }
    }

    private var decisionBinding: Binding<Bool> {
        Binding(get: {
            store.approval != nil || store.question != nil || store.plan != nil || store.prompt != nil
        }, set: { shown in
            if !shown, store.approval == nil, store.question == nil, store.plan == nil { store.prompt = nil }
        })
    }

    private var scopeGroups: [WorkspaceScope] { store.groups.map(WorkspaceScope.init) }

    private var activeScope: WorkspaceScope? {
        scopeGroups.first { $0.id == store.scopeID }
    }

    private var workspaceName: String {
        if let activeScope { return activeScope.name }
        return store.project.isEmpty ? "Global workspace" : URL(fileURLWithPath: store.project).lastPathComponent
    }

    private var conversationTitle: String {
        activeScope?.chats.first(where: { $0.id == store.sessionID })?.name ?? "New conversation"
    }

    private var sidebar: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 9) {
                WorkspaceMark(size: 27)
                Text("OpenKyrozen").font(.title3.weight(.semibold))
            }
            .accessibilityElement(children: .combine)
            .padding(.horizontal, 16).padding(.top, 8).padding(.bottom, 18)

            HStack(spacing: 7) {
                Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                TextField("Find a conversation", text: $search).textFieldStyle(.plain)
                if !search.isEmpty {
                    Button("Clear search", systemImage: "xmark.circle.fill") { search = "" }
                        .labelStyle(.iconOnly).buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 9).padding(.vertical, 6)
            .background(.quaternary.opacity(0.65), in: RoundedRectangle(cornerRadius: 7))
            .padding(.horizontal, 12)

            List(selection: selectedChat) {
                Section {
                    Button("New Conversation", systemImage: "square.and.pencil") { store.newChat() }
                        .disabled(store.busy || !store.ready)
                    Button("Open Project…", systemImage: "folder.badge.plus") { store.openProject() }
                        .disabled(store.busy || !store.ready)
                    Button("Library", systemImage: "books.vertical") { store.showLibrary = true }
                }
                .buttonStyle(.plain)
                ForEach(scopeGroups) { group in
                    let hits = group.chats.filter { search.isEmpty || $0.name.localizedCaseInsensitiveContains(search) }
                    if !hits.isEmpty || search.isEmpty {
                        Section {
                            ForEach(hits) { chat in
                                Label(chat.name, systemImage: "bubble.left")
                                    .lineLimit(1)
                                    .accessibilityLabel(chat.name)
                                    .accessibilityIdentifier("workspace.history.chat")
                                    .tag(WorkspaceChatSelection(scope: group.id, session: chat.id))
                                    .contextMenu {
                                        Button("Delete Conversation…", role: .destructive) {
                                            deletion = WorkspaceDeletion(scope: group.id, session: chat.id, name: chat.name, path: "")
                                        }
                                        .disabled(store.busy)
                                    }
                            }
                        } header: {
                            Label(group.name, systemImage: group.isProject ? "folder" : "tray.2")
                                .contextMenu {
                                    if group.isProject {
                                        Button("Show in Finder") {
                                            NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: group.path)])
                                        }
                                        Button("Move Project to Trash…", role: .destructive) {
                                            deletion = WorkspaceDeletion(scope: group.id, session: "", name: group.name, path: group.path)
                                        }
                                        .disabled(store.busy)
                                    } else {
                                        Button("Open Global Workspace", action: store.restoreGlobal).disabled(store.busy)
                                    }
                                }
                        }
                    }
                }
                if !search.isEmpty && !scopeGroups.contains(where: { $0.chats.contains(where: { $0.name.localizedCaseInsensitiveContains(search) }) }) {
                    Text("No matching conversations").font(.callout).foregroundStyle(.secondary)
                }
            }
            .listStyle(.sidebar)
            Divider().padding(.horizontal, 12)
            HStack(spacing: 8) {
                Image(systemName: store.busy ? "waveform" : (store.ready ? "checkmark.circle" : "circle.dotted"))
                    .foregroundStyle(store.ready ? Color.accentColor : Color.secondary)
                Text(store.status.isEmpty ? "Connecting…" : store.status)
                    .font(.caption).lineLimit(2).help(store.status)
                Spacer()
                if !store.connected {
                    Button("Reconnect", systemImage: "arrow.clockwise", action: store.start)
                        .labelStyle(.iconOnly).buttonStyle(.borderless).help("Reconnect to runtime")
                }
                SettingsLink { Label("Settings", systemImage: "gearshape") }
                    .labelStyle(.iconOnly).buttonStyle(.borderless).help("Settings")
            }
            .padding(.horizontal, 16).padding(.vertical, 13)
        }
    }

    private var selectedChat: Binding<WorkspaceChatSelection?> {
        Binding(get: { activeScope.map { WorkspaceChatSelection(scope: $0.id, session: store.sessionID) } },
                set: { target in
                    if let target, target.session != store.sessionID || target.scope != store.scopeID, !store.busy {
                        store.navigate(target.scope, target.session)
                    }
                })
    }

    private var welcome: some View {
        VStack(alignment: .leading, spacing: 0) {
            Spacer(minLength: 18)
            WorkspaceMark(size: 51).padding(.bottom, 19)
            Text("What are we working on?")
                .font(.system(size: 32, weight: .semibold, design: .default))
                .tracking(-0.8).accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("workspace.welcome.heading")
            Text("Ask about your files, plan a change, or start a task.")
                .font(.title3).foregroundStyle(.secondary).padding(.top, 7)
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 9) { welcomeActions }
                VStack(alignment: .leading, spacing: 8) { welcomeActions }
            }
            .padding(.top, 25)
            Spacer(minLength: 14)
        }
        .frame(maxWidth: 720, maxHeight: .infinity, alignment: .leading)
        .padding(.horizontal, 34)
    }

    @ViewBuilder private var welcomeActions: some View {
        Button("Open a Project", systemImage: "folder") { store.openProject() }
            .disabled(!store.ready || store.busy)
        if !store.configured {
            if !store.project.isEmpty {
                Button("Use Global Workspace", systemImage: "tray.2", action: store.restoreGlobal)
                    .disabled(!store.ready || store.busy)
            } else {
                Button("Choose Provider…", systemImage: "slider.horizontal.3") { store.command("/provider") }
                    .disabled(!store.ready || store.busy)
            }
        } else if !store.project.isEmpty {
            Button("Explore This Project", systemImage: "point.3.connected.trianglepath.dotted") {
                store.draft = "Explain how this project is organized and where I should start."
                editingDraft = true
            }
        }
    }

    private var composer: some View {
        VStack(alignment: .leading, spacing: 11) {
            if !store.attachments.isEmpty {
                ScrollView(.horizontal) {
                    HStack {
                        ForEach(Array(store.attachments.enumerated()), id: \.offset) { item in
                            HStack(spacing: 5) {
                                Label(item.element.lastPathComponent, systemImage: "paperclip")
                                Button {
                                    store.attachments.removeAll { $0 == item.element }
                                } label: { Image(systemName: "xmark.circle.fill") }
                                .buttonStyle(.borderless)
                                .accessibilityLabel("Remove \(item.element.lastPathComponent)")
                                .disabled(store.busy)
                            }
                                .font(.caption).padding(5)
                                .background(.quaternary, in: RoundedRectangle(cornerRadius: 5))
                        }
                    }
                }
                .scrollIndicators(.hidden)
            }
            TextField("Message OpenKyrozen", text: $store.draft, axis: .vertical)
                .textFieldStyle(.plain).lineLimit(2...7).font(.body)
                .focused($editingDraft).accessibilityIdentifier("workspace.composer")
                .onSubmit { if !store.busy, canSend { store.send() } }
            if !commandMatches.isEmpty {
                ScrollView(.horizontal) {
                    HStack(spacing: 6) {
                        ForEach(commandMatches, id: \.self) { command in
                            Button(command) { store.draft = command + " "; editingDraft = true }
                                .buttonStyle(.bordered).font(.system(.caption, design: .monospaced))
                        }
                    }
                }
                .scrollIndicators(.hidden).accessibilityLabel("Command suggestions")
            }
            HStack(spacing: 12) {
                Button("Attach Files…", systemImage: "paperclip", action: store.chooseAttachments)
                    .disabled(store.busy || !store.ready)
                    .labelStyle(.iconOnly).help("Attach files")
                Menu {
                    ForEach(["auto", "ask", "plan", "agent"], id: \.self) { value in
                        Button {
                            store.command("/mode " + value)
                        } label: {
                            if value == store.mode.lowercased() { Label(value.capitalized, systemImage: "checkmark") }
                            else { Text(value.capitalized) }
                        }
                    }
                } label: {
                    Label(store.mode.isEmpty ? "Auto" : store.mode.capitalized, systemImage: "slider.horizontal.3")
                }
                .menuStyle(.borderlessButton).fixedSize()
                .disabled(store.busy || !store.ready).help("Interaction mode")
                Spacer(minLength: 4)
                if !store.model.isEmpty || !store.provider.isEmpty {
                    Button(store.model.isEmpty ? store.provider : store.model) { store.command("/model") }
                        .font(.caption).lineLimit(1).truncationMode(.middle).help("Choose a model")
                        .disabled(store.busy || !store.ready)
                }
                Button(store.dictating ? "Stop Dictation" : "Dictate", systemImage: store.dictating ? "mic.fill" : "mic", action: store.toggleDictation)
                    .labelStyle(.iconOnly).help(store.dictating ? "Stop dictation" : "Dictate a message")
                    .foregroundStyle(store.dictating ? Color.accentColor : Color.secondary)
                    .disabled(!store.ready || store.busy)
                Button(action: { store.busy ? store.cancel() : store.send() }) {
                    Image(systemName: store.busy ? "stop.fill" : "arrow.up")
                        .font(.system(size: 13, weight: .bold))
                        .frame(width: 28, height: 28)
                        .foregroundStyle(Color(nsColor: .controlBackgroundColor))
                        .background(Circle().fill(Color.primary))
                }
                .disabled(!store.busy && !canSend)
                .keyboardShortcut(.return, modifiers: .command)
                .accessibilityLabel(store.busy ? "Stop generating" : "Send message")
                .help(store.busy ? "Stop generating" : "Send message (⌘Return)")
            }
            .buttonStyle(.plain).foregroundStyle(.secondary)
        }
        .padding(15)
        .modifier(WorkspaceComposerMaterial())
        .dropDestination(for: URL.self) { urls, _ in
            guard !store.busy, store.ready else { return false }
            let files = urls.filter(\.isFileURL)
            guard !files.isEmpty else { return false }
            store.stageAttachments(files)
            return true
        }
        .frame(maxWidth: 720)
        .padding(.horizontal, 28).padding(.top, 9).padding(.bottom, 19)
    }

    private var canSend: Bool {
        store.ready && (!store.draft.trimmed.isEmpty || !store.attachments.isEmpty)
    }

    private var commandMatches: [String] {
        let value = store.draft.lowercased()
        guard value.hasPrefix("/"), !value.contains(where: \.isWhitespace) else { return [] }
        return DesktopCommands.names.filter { $0.hasPrefix(value) }
    }
}

private struct WorkspaceComposerMaterial: ViewModifier {
    @Environment(\.accessibilityReduceTransparency) var reduceTransparency
    @ViewBuilder func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: 19, style: .continuous)
        if #available(macOS 26, *), !reduceTransparency {
            content.glassEffect(.regular, in: shape)
        } else {
            content.background(Color(nsColor: .controlBackgroundColor), in: shape)
                .overlay(shape.strokeBorder(.quaternary))
        }
    }
}

struct WorkspaceMark: View {
    var size: CGFloat
    var body: some View {
        Image(systemName: "square.3.layers.3d.down.right")
            .font(.system(size: size, weight: .medium))
            .symbolRenderingMode(.hierarchical)
            .foregroundStyle(.teal)
            .accessibilityHidden(true)
    }
}

private struct WorkspaceChatSelection: Hashable {
    let scope: String
    let session: String
}

private struct WorkspaceChat: Identifiable {
    let id: String
    let name: String
}

private struct WorkspaceScope: Identifiable {
    let id: String
    let name: String
    let path: String
    let isProject: Bool
    let chats: [WorkspaceChat]

    init(_ value: [String: Any]) {
        id = value["scope_id"] as? String ?? ""
        path = value["path"] as? String ?? ""
        isProject = value["scope"] as? String == "project"
        name = isProject ? (value["name"] as? String ?? "Project") : "Global workspace"
        chats = (value["chats"] as? [[String: Any]] ?? []).compactMap {
            guard let id = $0["session_id"] as? String else { return nil }
            return WorkspaceChat(id: id, name: $0["title"] as? String ?? "New conversation")
        }
    }
}

private struct WorkspaceDeletion: Identifiable {
    let id = UUID()
    let scope: String
    let session: String
    let name: String
    let path: String
    var isProject: Bool { session.isEmpty }
}

extension String {
    fileprivate var trimmed: String { trimmingCharacters(in: .whitespacesAndNewlines) }
}
