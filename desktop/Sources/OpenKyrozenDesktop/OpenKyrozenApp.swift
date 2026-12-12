import SwiftUI

@main
struct OpenKyrozenApp: App {
    @NSApplicationDelegateAdaptor(AppLifecycle.self) var delegate
    @StateObject private var store = DesktopStore()
    var body: some Scene {
        Window("OpenKyrozen", id: "workspace") {
            WorkspaceWindow(store: store)
                .task { delegate.store = store; store.start() }
        }
        .defaultSize(width: 1060, height: 740)
        .commands {
            CommandGroup(replacing: .newItem) {
                Button("New Conversation") { store.newChat() }.keyboardShortcut("n").disabled(!store.ready || store.busy)
                Button("Open Project…") { store.openProject() }.keyboardShortcut("o").disabled(!store.ready || store.busy)
            }
            CommandGroup(after: .appInfo) {
                Button("Check for Updates…") { Task { await store.checkForUpdates() } }
            }
            CommandMenu("Conversation") {
                Button("Find in Conversation…") { NotificationCenter.default.post(name: .findInTranscript, object: nil) }
                    .keyboardShortcut("f").disabled(store.entries.isEmpty)
                Button("Attach Files…") { store.chooseAttachments() }.keyboardShortcut("a", modifiers: [.command, .shift])
                Button("Stop Response") { store.cancel() }.keyboardShortcut(".").disabled(!store.busy)
                Divider()
                Button("Workspace Tools…") { store.showLibrary = true }.keyboardShortcut("l", modifiers: [.command, .shift])
            }
        }
        Settings { DesktopSettings(store: store) }
    }
}

private struct WorkspaceWindow: View {
    @Environment(\.openSettings) private var openSettings
    @ObservedObject var store: DesktopStore
    var body: some View {
        WorkspaceView(store: store)
            .frame(minWidth: 580, minHeight: 430)
            .sheet(isPresented: $store.showLibrary) {
                LibraryView(store: store, initialSection: store.librarySection)
            }
            .sheet(isPresented: $store.showGitHubSignIn) {
                GitHubSignInView(installer: store.gitHubLogin)
            }
            .alert("OpenKyrozen", isPresented: Binding(get: { store.errorMessage != nil }, set: { if !$0 { store.errorMessage = nil } })) {
                Button("OK") {}
            } message: { Text(store.errorMessage ?? "") }
            .onReceive(NotificationCenter.default.publisher(for: .desktopSettings)) { _ in openSettings() }
            .onReceive(NotificationCenter.default.publisher(for: NSApplication.willTerminateNotification)) { _ in store.stop() }
    }
}

@MainActor
final class AppLifecycle: NSObject, NSApplicationDelegate {
    weak var store: DesktopStore?
    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        if store?.busy == true {
            let alert = NSAlert()
            alert.messageText = "Stop the active turn and quit?"
            alert.informativeText = "The runtime will stop. Actions that have already completed stay in effect."
            alert.addButton(withTitle: "Keep Working"); alert.addButton(withTitle: "Stop and Quit")
            if alert.runModal() != .alertSecondButtonReturn { return .terminateCancel }
        }
        guard let store else { return .terminateNow }
        store.stop { sender.reply(toApplicationShouldTerminate: true) }
        return .terminateLater
    }
}

private struct GitHubSignInView: View {
    @ObservedObject var installer: BrowserSupport
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Label("Sign In to GitHub", systemImage: "person.badge.key").font(.title2.bold())
            Text(installer.message).font(.body.monospaced()).textSelection(.enabled)
            HStack {
                if installer.running { ProgressView().controlSize(.small) }
                Spacer()
                Button(installer.running ? "Cancel Sign-In" : "Done") {
                    if installer.running { installer.cancel() }
                    dismiss()
                }
            }
        }.padding(24).frame(minWidth: 400, maxWidth: 540)
    }
}
