import AppKit
import AVFoundation
import Combine
import Speech

@MainActor
final class DesktopSpeech {
    private let synthesizer = AVSpeechSynthesizer()
    private var engine: AVAudioEngine?
    private var task: SFSpeechRecognitionTask?
    private var generation = UUID()

    func speak(_ text: String) {
        synthesizer.stopSpeaking(at: .immediate)
        synthesizer.speak(AVSpeechUtterance(string: text))
    }

    func stop() {
        generation = UUID()
        task?.cancel()
        task = nil
        if let engine {
            engine.stop()
            engine.inputNode.removeTap(onBus: 0)
        }
        engine = nil
    }

    func begin(onText: @escaping (String) -> Void, onEnd: @escaping (String?) -> Void) async {
        stop()
        let id = generation
        let microphone = await AVCaptureDevice.requestAccess(for: .audio)
        guard microphone, generation == id else { onEnd("Allow microphone access in System Settings to dictate."); return }
        let permission = await withCheckedContinuation { continuation in
            SFSpeechRecognizer.requestAuthorization { continuation.resume(returning: $0) }
        }
        guard generation == id else { return }
        guard permission == .authorized, let recognizer = SFSpeechRecognizer(), recognizer.isAvailable else {
            onEnd("Speech recognition is unavailable. Check Speech Recognition in System Settings."); return
        }
        let engine = AVAudioEngine()
        let input = engine.inputNode
        let format = input.outputFormat(forBus: 0)
        guard format.channelCount > 0 && format.sampleRate > 0 else { onEnd("Select an available microphone."); return }
        let request = SFSpeechAudioBufferRecognitionRequest()
        request.shouldReportPartialResults = true
        if recognizer.supportsOnDeviceRecognition { request.requiresOnDeviceRecognition = true }
        input.installTap(onBus: 0, bufferSize: 1024, format: format) { buffer, _ in request.append(buffer) }
        self.engine = engine
        do { try engine.start() } catch { stop(); onEnd(error.localizedDescription); return }
        task = recognizer.recognitionTask(with: request) { [weak self] result, error in
            Task { @MainActor in
                guard let self, self.generation == id else { return }
                if let result { onText(result.bestTranscription.formattedString) }
                if error != nil || result?.isFinal == true { self.stop(); onEnd(error?.localizedDescription) }
            }
        }
    }
}

@MainActor
final class BrowserSupport: ObservableObject {
    @Published var message = ""
    @Published var running = false
    private var child: Process?
    func cancel() { if let child, child.isRunning { child.terminate() } }

    func install() {
        launch(RuntimeConnection.python, arguments: ["-I", "-B", "-m", "playwright", "install", "chromium"],
               started: "Installing Chromium…", success: "Chromium is ready.")
    }

    func launch(_ url: URL, arguments: [String], started: String, success: String) {
        guard !running else { return }
        let process = Process()
        let pipe = Pipe()
        process.executableURL = url
        process.arguments = arguments
        process.standardOutput = pipe
        process.standardError = pipe
        process.standardInput = FileHandle.nullDevice
        child = process
        do { try process.run() } catch { child = nil; message = error.localizedDescription; return }
        running = true
        message = started
        DispatchQueue.global(qos: .utility).async {
            var detail = ""
            while true {
                let data = pipe.fileHandleForReading.availableData
                if data.isEmpty { break }
                detail = String((detail + String(decoding: data, as: UTF8.self)).suffix(1600))
                let update = detail
                DispatchQueue.main.async { self.message = update }
            }
            process.waitUntilExit()
            let code = process.terminationStatus
            let result = code == 0 ? success : "Operation stopped (exit \(code)).\n\(detail)"
            DispatchQueue.main.async { self.message = result; self.running = false; self.child = nil }
        }
    }
}

extension DesktopStore {
    func speak(_ text: String) { speech.speak(text) }
    func toggleDictation() {
        if dictating { speech.stop(); dictating = false; return }
        dictating = true
        let prefix = draft.isEmpty ? "" : draft + " "
        Task {
            await speech.begin { [weak self] text in self?.draft = prefix + text } onEnd: { [weak self] error in
                self?.dictating = false
                if let error { self?.errorMessage = error }
            }
        }
    }

    func startGitHubLogin(_ prompt: JSONObject) {
        guard let path = prompt["binary"] as? String, path.hasPrefix("/"),
              let host = prompt["hostname"] as? String else { errorMessage = "The GitHub CLI is unavailable."; return }
        showGitHubSignIn = true
        gitHubLogin.launch(URL(fileURLWithPath: path),
                         arguments: ["auth", "login", "--hostname", host, "--web", "--git-protocol", "https"],
                         started: "Starting GitHub device sign-in…", success: "GitHub sign-in completed.")
    }

    func checkForUpdates() async {
        struct Release: Decodable {
            struct Asset: Decodable { let name: String; let browser_download_url: URL }
            let tag_name: String
            let assets: [Asset]
        }
        do {
            let (data, response) = try await URLSession.shared.data(from: URL(string: "https://api.github.com/repos/EvanProgramming/OpenKyrozen/releases?per_page=50")!)
            guard (response as? HTTPURLResponse)?.statusCode == 200 else { throw DesktopFailure("GitHub could not provide the release list. Try again later.") }
            #if arch(arm64)
            let architecture = "arm64"
            #else
            let architecture = "x86_64"
            #endif
            let releases = try JSONDecoder().decode([Release].self, from: data)
            let current = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0"
            for release in releases {
                let version = release.tag_name.trimmingCharacters(in: CharacterSet(charactersIn: "v"))
                guard version.compare(current, options: .numeric) == .orderedDescending,
                      let asset = release.assets.first(where: {
                          let name = $0.name.lowercased()
                          return name.contains("openkyrozen") && name.contains(architecture) && name.hasSuffix(".zip")
                      }), asset.browser_download_url.host == "github.com" else { continue }
                let alert = NSAlert()
                alert.messageText = "OpenKyrozen \(version) is available"
                alert.informativeText = "Download the complete Mac app for this computer."
                alert.addButton(withTitle: "Download"); alert.addButton(withTitle: "Later")
                if alert.runModal() == .alertFirstButtonReturn { NSWorkspace.shared.open(asset.browser_download_url) }
                return
            }
            let alert = NSAlert(); alert.messageText = "You’re up to date"
            alert.informativeText = "There is no newer Mac download for this computer."; alert.runModal()
        } catch { errorMessage = error.localizedDescription }
    }
}
