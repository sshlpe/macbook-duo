import AppKit
import DuoCore

/// Portapapeles de texto entre el Mac y el teléfono (E5). El Mac no avisa cuando cambia su portapapeles: se
/// mira `changeCount` cada medio segundo mientras hay sesión, que es barato (no lee el contenido).
final class ClipboardSync {
    static let maxBytes = 256 << 10 // más que esto no es texto para pegar en el teléfono

    private let send: (String) -> Void
    private var timer: Timer?
    private var lastCount = NSPasteboard.general.changeCount

    init(send: @escaping (String) -> Void) { self.send = send }

    /// Al conectar se manda lo que haya, así el teléfono tiene algo para copiar de entrada.
    func start() {
        lastCount = -1
        poll()
        timer = Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { [weak self] _ in self?.poll() }
    }

    func stop() { timer?.invalidate(); timer = nil }

    private func poll() {
        let pb = NSPasteboard.general
        guard pb.changeCount != lastCount else { return }
        lastCount = pb.changeCount
        // Lo marcado como oculto o transitorio (gestores de contraseñas) no sale del Mac (nspasteboard.org).
        let types = pb.types ?? []
        if types.contains(NSPasteboard.PasteboardType("org.nspasteboard.ConcealedType"))
            || types.contains(NSPasteboard.PasteboardType("org.nspasteboard.TransientType")) { return }
        guard let text = pb.string(forType: .string), !text.isEmpty, text.utf8.count <= Self.maxBytes else { return }
        send(text)
    }

    /// Texto que llega del teléfono. Se anota el changeCount resultante para no devolvérselo como cambio.
    func set(_ text: String) {
        let pb = NSPasteboard.general
        pb.clearContents()
        pb.setString(text, forType: .string)
        lastCount = pb.changeCount
    }
}
