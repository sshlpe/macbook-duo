import Foundation

/// Log con marca de tiempo. Nunca registra contenido de texto ni portapapeles (seguridad.md).
/// En la app instalada (con bundle id) también va a ~/Library/Logs/Tinybook/host.log, para poder
/// diagnosticar sin una terminal abierta.
public func duoLog(_ msg: String) {
    let line = "[\(LogFile.stamp())] \(msg)"
    print(line)
    LogFile.shared?.write(line)
}

/// Línea periódica de diagnóstico (cada ~2 s): se escribe siempre que algo esté fuera de lo normal (`unusual`,
/// marcada con ⚠︎) y, si todo va bien, como resumen a lo más una vez por `every` segundos por cada `key`.
/// Así el log dura días y al revisarlo saltan a la vista los momentos con problemas.
public func duoLogPeriodic(_ key: String, unusual: Bool, every: Double = 60, _ msg: @autoclosure () -> String) {
    let now = Date().timeIntervalSince1970
    let due = PeriodicLog.lock.withLock { () -> Bool in
        guard unusual || now - (PeriodicLog.last[key] ?? 0) >= every else { return false }
        PeriodicLog.last[key] = now
        return true
    }
    if due { duoLog((unusual ? "⚠︎ " : "") + msg()) }
}

/// El archivo del registro (nil en desarrollo, sin bundle id).
public var duoLogFile: URL? { LogFile.shared?.url }

private enum PeriodicLog {
    static let lock = NSLock()
    nonisolated(unsafe) static var last: [String: Double] = [:]
}

final class LogFile {
    static let shared: LogFile? = Bundle.main.bundleIdentifier == nil ? nil : LogFile()
    private let queue = DispatchQueue(label: "duo.log")
    private static let maxBytes = 5_000_000
    private static let keep = 4 // archivos viejos además de host.log
    let url: URL
    private static let fmt: DateFormatter = { let f = DateFormatter(); f.dateFormat = "yyyy-MM-dd HH:mm:ss.SSS"; return f }()

    static func stamp() -> String { fmt.string(from: Date()) }

    private init() {
        let logs = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Logs")
        let dir = logs.appendingPathComponent("Tinybook")
        let legacy = logs.appendingPathComponent("MacBook Duo") // nombre anterior de la app
        if !FileManager.default.fileExists(atPath: dir.path) { try? FileManager.default.moveItem(at: legacy, to: dir) }
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        url = dir.appendingPathComponent("host.log")
    }

    func write(_ line: String) {
        queue.async { [url] in
            // Rotación: al pasar 5 MB, host.log → host.1.log → … → host.4.log (el más viejo se borra). Máximo ~25 MB.
            if let size = (try? FileManager.default.attributesOfItem(atPath: url.path))?[.size] as? Int, size > Self.maxBytes {
                let dir = url.deletingLastPathComponent()
                func file(_ i: Int) -> URL { dir.appendingPathComponent("host.\(i).log") }
                try? FileManager.default.removeItem(at: file(Self.keep))
                for i in stride(from: Self.keep - 1, through: 1, by: -1) { try? FileManager.default.moveItem(at: file(i), to: file(i + 1)) }
                try? FileManager.default.moveItem(at: url, to: file(1))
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
