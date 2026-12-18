import Foundation

/// Log con marca de tiempo. Nunca registra contenido de texto ni portapapeles (seguridad.md).
/// En la app instalada (con bundle id) también va a ~/Library/Logs/MacBook Duo/host.log, para poder
/// diagnosticar sin una terminal abierta.
public func duoLog(_ msg: String) {
    let line = "[\(LogFile.stamp())] \(msg)"
    print(line)
    LogFile.shared?.write(line)
}

final class LogFile {
    static let shared: LogFile? = Bundle.main.bundleIdentifier == nil ? nil : LogFile()
    private let queue = DispatchQueue(label: "duo.log")
    private let url: URL
    private static let fmt: DateFormatter = { let f = DateFormatter(); f.dateFormat = "yyyy-MM-dd HH:mm:ss.SSS"; return f }()

    static func stamp() -> String { fmt.string(from: Date()) }

    private init() {
        let dir = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Logs/MacBook Duo")
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        url = dir.appendingPathComponent("host.log")
    }

    func write(_ line: String) {
        queue.async { [url] in
            // Rotación simple: al pasar 2 MB, el log anterior queda como host.1.log.
            if let size = (try? FileManager.default.attributesOfItem(atPath: url.path))?[.size] as? Int, size > 2_000_000 {
                let old = url.deletingLastPathComponent().appendingPathComponent("host.1.log")
                try? FileManager.default.removeItem(at: old)
                try? FileManager.default.moveItem(at: url, to: old)
            }
            let data = Data((line + "\n").utf8)
            if let h = try? FileHandle(forWritingTo: url) {
                h.seekToEndOfFile(); h.write(data); try? h.close()
            } else {
                try? data.write(to: url)
            }
        }
    }
}
