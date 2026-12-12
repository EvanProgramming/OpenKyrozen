import SwiftUI
import Security

enum RuntimePreferences {
    static let variables = ["KYROZEN_MODEL_SIMPLE", "KYROZEN_MODEL_COMPLEX", "KYROZEN_CONTEXT_WINDOW_TOKENS",
                            "KYROZEN_BASE_URL", "KYROZEN_AGENT_CONFIG", "AZURE_OPENAI_ENDPOINT", "AWS_PROFILE",
                            "AWS_REGION", "GOOGLE_CLOUD_PROJECT", "GOOGLE_CLOUD_LOCATION", "GOOGLE_APPLICATION_CREDENTIALS"]
    static let credentials = ["DEEPSEEK_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "ZAI_API_KEY",
                              "MOONSHOT_API_KEY", "OPENROUTER_API_KEY", "GROQ_API_KEY", "MISTRAL_API_KEY", "XAI_API_KEY",
                              "TOGETHER_API_KEY", "FIREWORKS_API_KEY", "COHERE_API_KEY", "AZURE_OPENAI_API_KEY", "PERPLEXITY_API_KEY"]
    private static func keychainQuery(_ name: String) -> [String: Any] {
        [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: "dev.openkyrozen.desktop.providers",
         kSecAttrAccount as String: name]
    }
    static func setCredential(_ name: String, value: String) throws {
        guard credentials.contains(name) else { throw DesktopFailure("Unknown credential.") }
        let query = keychainQuery(name)
        let code: OSStatus
        if value.isEmpty {
            code = SecItemDelete(query as CFDictionary)
        } else {
            let attributes = [kSecValueData as String: Data(value.utf8)]
            let updated = SecItemUpdate(query as CFDictionary, attributes as CFDictionary)
            code = updated == errSecItemNotFound ? SecItemAdd(query.merging(attributes) { _, b in b } as CFDictionary, nil) : updated
        }
        guard code == errSecSuccess || (value.isEmpty && code == errSecItemNotFound) else { throw DesktopFailure("Keychain returned error \(code).") }
    }
    static func apply(to environment: inout [String: String], defaults: UserDefaults) {
        for name in variables {
            if let value = defaults.string(forKey: name), !value.isEmpty { environment[name] = value }
        }
        // Only access credentials that the user explicitly configured for this app.
        for name in defaults.stringArray(forKey: "keychainProviders") ?? [] where credentials.contains(name) {
            var query = keychainQuery(name)
            query[kSecReturnData as String] = true
            var result: CFTypeRef?
            if SecItemCopyMatching(query as CFDictionary, &result) == errSecSuccess, let bytes = result as? Data,
               let value = String(data: bytes, encoding: .utf8) { environment[name] = value }
        }
    }
}

struct DesktopSettings: View {
    @ObservedObject var store: DesktopStore
    @Environment(\.openWindow) private var openWindow
    @Environment(\.dismiss) private var dismiss
    @State private var option = RuntimePreferences.variables[0]
    @State private var value = ""
    @State private var credential = RuntimePreferences.credentials[0]
    @State private var password = ""
    @State private var notice = ""
    @State private var consent = false
    @State private var hostPort = "8000"
    @State private var serverToken = ""
    @State private var server: JSONObject = [:]
    private func action(_ command: String) {
        openWindow(id: "workspace"); dismiss(); store.command(command)
    }

    var body: some View {
        TabView {
            Form {
                Section("Connection") {
                    LabeledContent("Provider", value: store.provider.capitalized)
                    LabeledContent("Model", value: store.model)
                    HStack { Button("Choose Provider…") { action("/provider") }; Button("Change Model…") { action("/model") }; Button("Set API Key…") { action("/api_key") } }
                    HStack { Button("New Custom Provider…") { action("/custom-provider create") }; Button("View Profiles") { action("/custom-provider list") } }
                }
                Section("Routing and cloud configuration") {
                    Picker("Setting", selection: $option) { ForEach(RuntimePreferences.variables, id: \.self) { Text($0).tag($0) } }
                    TextField("Value", text: $value)
                    Button("Save Setting") { store.defaults.set(value, forKey: option); notice = "Saved. Reopen OpenKyrozen to apply this setting." }
                }
                Section("Additional provider credentials") {
                    Picker("Provider key", selection: $credential) { ForEach(RuntimePreferences.credentials, id: \.self) { Text($0).tag($0) } }
                    SecureField("API key", text: $password)
                    HStack {
                        Button("Save to Keychain") { saveCredential(password) }.disabled(password.isEmpty)
                        Button("Remove Saved Key") { saveCredential("") }
                    }
                }
                if !notice.isEmpty { Text(notice).font(.callout) }
            }.tabItem { Label("Providers", systemImage: "network") }
            Form {
                Section("Conversation") {
                    LabeledContent("Current permissions", value: store.interaction["permission_mode"] as? String ?? "ask")
                    Picker("Permissions", selection: Binding(get: { store.interaction["permission_mode"] as? String ?? "ask" }, set: { action("/permissions " + $0) })) {
                        Text("Ask for approval").tag("ask"); Text("Full with Jev").tag("full_jev"); Text("Full").tag("full")
                    }
                    HStack { Button("Learning Preferences…") { action("/self-learning") }; Button("View Skills") { openTools(.skills) } }
                    HStack { Button("Project Plugins in Finder…") { showPlugins() }.disabled(store.project.isEmpty); Button("Learning Evidence") { openTools(.learning) } }
                }
                Section("Decision Assist") {
                    LabeledContent("Backend", value: (store.interaction["decision_assist"] as? JSONObject)?["backend"] as? String ?? "off")
                    Toggle("Allow local Kev to process private context", isOn: $consent)
                    HStack {
                        Button("Use Kev") { action("/decision-assist kev yes") }.disabled(!consent)
                        Button("Use Jev") { action("/decision-assist jev") }
                        Button("Revoke Consent") { action("/decision-assist revoke") }
                        Button("Turn Off") { action("/decision-assist off") }
                    }
                }
                Section("System One") {
                    HStack { Button("Use Jev") { action("/system-one jev") }; Button("Use Local Kev") { action("/system-one kev") }; Button("Turn Off") { action("/system-one off") } }
                }
            }.tabItem { Label("Agent", systemImage: "slider.horizontal.3") }
            Form {
                Section("Local API and MCP") {
                    LabeledContent("Service", value: server["running"] as? Bool == true ? "Listening on 127.0.0.1:\(server["port"] as? Int ?? 0)" : "Stopped")
                    TextField("Port", text: $hostPort)
                    SecureField("Access token", text: $serverToken)
                    HStack {
                        Button("Start Service") { serverAction("start") }.disabled(server["running"] as? Bool == true || serverToken.isEmpty)
                        Button("Stop Service") { serverAction("stop") }.disabled(server["running"] as? Bool != true)
                        Button("Manage Webhooks") { openTools(.integrations) }
                    }
                }
                Section("GitHub and browser") {
                    HStack { Button("GitHub Status") { action("/github status") }; Button("Sign In to GitHub…") { action("/github login") } }
                    BrowserInstallerView(installer: store.installer)
                }
                if !notice.isEmpty { Text(notice).font(.callout) }
            }.tabItem { Label("Integrations", systemImage: "puzzlepiece.extension") }
        }.formStyle(.grouped).padding(12).frame(width: 590, height: 510)
        .onAppear { value = store.defaults.string(forKey: option) ?? ""; if store.ready { serverAction("status") } }
        .onChange(of: option) { _, key in value = store.defaults.string(forKey: key) ?? ""; notice = "" }
    }

    private func openTools(_ section: LibrarySection) {
        dismiss(); openWindow(id: "workspace"); store.librarySection = section; store.showLibrary = true
    }
    private func showPlugins() {
        let directory = URL(fileURLWithPath: store.project, isDirectory: true).appendingPathComponent("plugins", isDirectory: true)
        do {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            NSWorkspace.shared.open(directory)
        } catch { notice = error.localizedDescription }
    }
    private func saveCredential(_ key: String) {
        do {
            try RuntimePreferences.setCredential(credential, value: key)
            var providers = Set(store.defaults.stringArray(forKey: "keychainProviders") ?? [])
            if key.isEmpty { providers.remove(credential) } else { providers.insert(credential) }
            store.defaults.set(Array(providers), forKey: "keychainProviders")
            notice = key.isEmpty ? "Credential removed. Reopen OpenKyrozen to apply." : "Credential saved. Reopen OpenKyrozen to apply."
            password = ""
        } catch { notice = error.localizedDescription }
    }
    private func serverAction(_ action: String) {
        var fields: JSONObject = ["action": action]
        if action == "start" {
            guard let port = Int(hostPort), (1...65535).contains(port) else { notice = "Enter a TCP port between 1 and 65535."; return }
            fields["port"] = port; fields["token"] = serverToken
        }
        Task {
            do { server = try await store.operation("desktop_server", fields) as? JSONObject ?? [:]; serverToken = ""; notice = "" }
            catch { notice = error.localizedDescription }
        }
    }
}

private struct BrowserInstallerView: View {
    @ObservedObject var installer: BrowserSupport
    var body: some View {
        HStack {
            Button("Install or Repair Chromium") { installer.install() }.disabled(installer.running)
            if installer.running { ProgressView().controlSize(.small); Button("Cancel") { installer.cancel() } }
        }
        if !installer.message.isEmpty { Text(installer.message).font(.callout).lineLimit(6).textSelection(.enabled) }
    }
}
