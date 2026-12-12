import Foundation

typealias JSONObject = [String: Any]

struct DesktopFailure: LocalizedError {
    var message: String
    var errorDescription: String? { message }
    init(_ message: String) { self.message = message }
}

func formattedValue(_ value: Any?) -> String {
    guard let value, !(value is NSNull) else { return "" }
    if let text = value as? String { return text }
    if let bytes = try? JSONSerialization.data(withJSONObject: value, options: [.fragmentsAllowed, .prettyPrinted, .sortedKeys, .withoutEscapingSlashes]) {
        return String(decoding: bytes, as: UTF8.self)
    }
    return String(describing: value)
}

/// Consumes ordered stdout data only. The bridge uses versioned JSON lines and fragments large projections.
struct RuntimeFrames {
    private var buffer = Data()
    private var transfers: [String: (next: Int, total: Int, data: Data)] = [:]
    static let lineLimit = 65_536

    mutating func receive(_ bytes: Data) throws -> [JSONObject] {
        buffer.append(bytes)
        var events: [JSONObject] = []
        while let end = buffer.firstIndex(of: 10) {
            let line = buffer[..<end]
            guard line.count <= Self.lineLimit else { throw DesktopFailure("The runtime sent an oversized message.") }
            buffer = Data(buffer[buffer.index(after: end)...])
            guard !line.isEmpty else { continue }
            let event = try Self.decode(Data(line))
            if event["event"] as? String != "desktop_chunk" { events.append(event); continue }
            guard let key = event["transfer_id"] as? String, let index = event["index"] as? Int,
                  let total = event["total"] as? Int, (1...8192).contains(total), index >= 0, index < total,
                  let encoded = event["base64"] as? String, let part = Data(base64Encoded: encoded) else {
                throw DesktopFailure("The runtime sent an invalid data fragment.")
            }
            var transfer = transfers.removeValue(forKey: key) ?? (0, total, Data())
            guard transfer.next == index, transfer.total == total,
                  transfer.data.count + part.count <= 128 * 1024 * 1024, transfers.count < 16 else {
                throw DesktopFailure("The runtime response was interrupted or exceeded the display limit.")
            }
            transfer.data.append(part)
            transfer.next += 1
            if transfer.next == total { events.append(try Self.decode(transfer.data)) }
            else { transfers[key] = transfer }
        }
        guard buffer.count <= Self.lineLimit else { throw DesktopFailure("The runtime sent an incomplete message.") }
        return events
    }

    static func decode(_ bytes: Data) throws -> JSONObject {
        guard let event = try JSONSerialization.jsonObject(with: bytes) as? JSONObject,
              event["v"] as? Int == 1, event["event"] is String else { throw DesktopFailure("The runtime protocol is incompatible.") }
        return event
    }
}

final class RuntimeConnection {
    static var python: URL { Bundle.main.bundleURL.appendingPathComponent("Contents/Resources/runtime/bin/python3.12") }
    let process = Process()
    private let executable: URL
    private let arguments: [String]
    private let defaults: UserDefaults
    private let input = Pipe()
    private let writer = DispatchQueue(label: "org.openkyrozen.desktop.commands")
    private let onExit: (String) -> Void
    private let onEvent: (JSONObject) -> Void

    init(executable: URL = RuntimeConnection.python, arguments: [String] = ["-I", "-B", "-u", "-m", "openkyrozen.interfaces.desktop"],
         defaults: UserDefaults = .standard, onEvent: @escaping (JSONObject) -> Void, onExit: @escaping (String) -> Void) {
        self.executable = executable
        self.arguments = arguments
        self.defaults = defaults
        self.onEvent = onEvent
        self.onExit = onExit
    }

    func start() throws {
        let interpreter = executable
        guard FileManager.default.isExecutableFile(atPath: interpreter.path) else {
            throw DesktopFailure("The bundled OpenKyrozen runtime is missing. Open the packaged OpenKyrozen.app.")
        }
        let output = Pipe()
        process.executableURL = interpreter
        process.arguments = arguments
        var environment = ProcessInfo.processInfo.environment
        RuntimePreferences.apply(to: &environment, defaults: defaults)
        environment["PYTHONDONTWRITEBYTECODE"] = "1"
        process.environment = environment
        process.currentDirectoryURL = URL(fileURLWithPath: NSHomeDirectory(), isDirectory: true)
        process.standardInput = input
        process.standardOutput = output
        // Provider libraries may put private diagnostics on stderr; never mix those with chat.
        process.standardError = FileHandle.nullDevice
        _ = fcntl(input.fileHandleForWriting.fileDescriptor, F_SETNOSIGPIPE, 1)
        try process.run()
        DispatchQueue.global(qos: .userInitiated).async { [self] in
            var frames = RuntimeFrames()
            var failure: String?
            do {
                while true {
                    // Darwin FileHandle.read(upToCount:) waits to fill the buffer on a live pipe.
                    let data = output.fileHandleForReading.availableData
                    if data.isEmpty { break }
                    for event in try frames.receive(data) {
                        DispatchQueue.main.async { self.onEvent(event) }
                    }
                }
            } catch {
                failure = error.localizedDescription
                if process.isRunning { process.terminate() }
            }
            process.waitUntilExit()
            let reason = failure ?? "Runtime stopped (exit \(process.terminationStatus))."
            DispatchQueue.main.async { self.onExit(reason) }
        }
    }

    static func packet(_ command: JSONObject) throws -> Data {
        var data = try JSONSerialization.data(withJSONObject: command)
        guard data.count < RuntimeFrames.lineLimit else { throw DesktopFailure("This request is too large. Shorten the text or attach a file.") }
        data.append(10)
        return data
    }

    func send(_ command: JSONObject) throws {
        let packet = try Self.packet(command)
        writer.async { [self] in
            do { try input.fileHandleForWriting.write(contentsOf: packet) }
            catch { DispatchQueue.main.async { self.onExit("Lost the connection to the runtime.") } }
        }
    }

    func stop(completion: (() -> Void)? = nil) {
        try? send(["command": "shutdown", "v": 1])
        writer.async { [self] in try? input.fileHandleForWriting.close() }
        guard let completion else { return }
        DispatchQueue.global(qos: .userInitiated).async { [self] in
            let limit = Date().addingTimeInterval(8)
            while process.isRunning && Date() < limit { Thread.sleep(forTimeInterval: 0.1) }
            if process.isRunning { process.terminate() }
            DispatchQueue.main.async { completion() }
        }
    }
}
