import DuoCore
import Foundation
import WebRTC

/// Recibe un archivo del teléfono por su DataChannel temporal ("file:<id>", protocolo.md): primero un texto con
/// nombre y tamaño, después los bytes y al final "end". Se escribe a un `.part` oculto en ~/Downloads y al
/// terminar se renombra al primer nombre libre ("foto.jpg", "foto 2.jpg", …), como hace el Finder.
final class FileReceiver: NSObject, RTCDataChannelDelegate {
    let id: String
    private let channel: RTCDataChannel
    private let done: (FileReceiver, Result<String, Error>) -> Void
    /// Todo en una cola serie: los mensajes llegan en orden y no se escribe en el hilo principal.
    private let queue = DispatchQueue(label: "duo.file")
    private var name = "archivo", size = 0, received = 0
    private var part: URL?
    private var handle: FileHandle?
    private var finished = false

    static let maxBytes = 4 << 30 // 4 GiB: más que eso no es un caso de uso del teléfono

    init(channel: RTCDataChannel, id: String, done: @escaping (FileReceiver, Result<String, Error>) -> Void) {
        self.channel = channel
        self.id = id
        self.done = done
        super.init()
        queue.suspend() // nada se procesa hasta que la sesión confirme que está autenticada (accept)
        channel.delegate = self
    }

    func accept() { queue.resume() }

    /// La sesión se cerró o no estaba autenticada: se descarta lo recibido.
    func cancel(_ reason: String) { queue.async { self.fail(reason) } }

    func dataChannelDidChangeState(_ dataChannel: RTCDataChannel) {
        guard dataChannel.readyState == .closed else { return }
        queue.async { self.fail("el teléfono cortó la transferencia") }
    }

    func dataChannel(_ dataChannel: RTCDataChannel, didReceiveMessageWith buffer: RTCDataBuffer) {
        let data = buffer.data, binary = buffer.isBinary
        queue.async { self.receive(data, binary: binary) }
    }

    private func receive(_ data: Data, binary: Bool) {
        guard !finished else { return }
        do {
            if binary {
                guard let handle else { throw err("llegaron datos antes del encabezado") }
                received += data.count
                guard received <= size else { throw err("llegaron más bytes que los anunciados") }
                try handle.write(contentsOf: data)
            } else if handle == nil {
                struct Header: Decodable { let name: String; let size: Int }
                let h = try JSONDecoder().decode(Header.self, from: data)
                guard h.size >= 0, h.size <= Self.maxBytes else { throw err("archivo demasiado grande") }
                name = Self.safeName(h.name)
                size = h.size
                let dir = try Self.downloads()
                let p = dir.appendingPathComponent(".\(name).\(id.prefix(8)).part")
                guard FileManager.default.createFile(atPath: p.path, contents: nil) else { throw err("no se pudo escribir en Descargas") }
                part = p
                handle = try FileHandle(forWritingTo: p)
                duoLog("archivo: recibiendo \(name) (\(size) bytes)")
            } else if String(data: data, encoding: .utf8) == "end" {
                guard received == size, let part else { throw err("llegaron \(received) de \(size) bytes") }
                try handle?.close()
                handle = nil
                let dest = try Self.freeName(name, in: part.deletingLastPathComponent())
                try FileManager.default.moveItem(at: part, to: dest)
                finished = true
                duoLog("archivo: guardado \(dest.lastPathComponent)")
                channel.close()
                let saved = dest.lastPathComponent
                DispatchQueue.main.async { self.done(self, .success(saved)) }
            }
        } catch {
            fail(error.localizedDescription)
        }
    }

    private func fail(_ reason: String) {
        guard !finished else { return }
        finished = true
        try? handle?.close()
        handle = nil
        if let part { try? FileManager.default.removeItem(at: part) }
        duoLog("archivo: \(name) falló: \(reason)")
        channel.close()
        DispatchQueue.main.async { self.done(self, .failure(self.err(reason))) }
    }

    private func err(_ s: String) -> NSError { NSError(domain: "DuoHost.file", code: 1, userInfo: [NSLocalizedDescriptionKey: s]) }

    private static func downloads() throws -> URL {
        try FileManager.default.url(for: .downloadsDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
    }

    /// Solo el último componente, sin separadores ni nombre oculto: el teléfono no elige dónde se escribe.
    static func safeName(_ raw: String) -> String {
        var n = (raw as NSString).lastPathComponent
            .replacingOccurrences(of: "/", with: "-").replacingOccurrences(of: ":", with: "-")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        while n.hasPrefix(".") { n.removeFirst() }
        if n.isEmpty { n = "archivo" }
        return String(n.prefix(200))
    }

    static func freeName(_ name: String, in dir: URL) throws -> URL {
        let fm = FileManager.default
        let ext = (name as NSString).pathExtension
        let stem = (name as NSString).deletingPathExtension
        for i in 1...999 {
            let n = i == 1 ? name : (ext.isEmpty ? "\(stem) \(i)" : "\(stem) \(i).\(ext)")
            let u = dir.appendingPathComponent(n)
            if !fm.fileExists(atPath: u.path) { return u }
        }
        throw NSError(domain: "DuoHost.file", code: 2, userInfo: [NSLocalizedDescriptionKey: "no hay un nombre libre para \(name)"])
    }
}
