import Foundation

/// Log con marca de tiempo. Nunca registra contenido de texto ni portapapeles (seguridad.md).
public func duoLog(_ msg: String) {
    let f = DateFormatter()
    f.dateFormat = "HH:mm:ss.SSS"
    print("[\(f.string(from: Date()))] \(msg)")
}
