import AppKit
import DuoCore

/// Los monitores reales del Mac, para el selector de pantalla del teléfono (`display.list`).
///
/// Mientras la pantalla virtual ("A la medida") está activa, el monitor que reemplaza la espeja: sigue online
/// pero no aparece en `NSScreen.screens`, no es la principal y sus bounds son los de la virtual. Por eso el
/// nombre, el lugar y cuál era la principal se recuerdan de la última vez que se vieron sin espejo.
final class Displays {
    private var names: [CGDirectDisplayID: String] = [:]
    private var frames: [CGDirectDisplayID: CGRect] = [:]
    private var mainReal: CGDirectDisplayID = CGMainDisplayID()
    private var observer: NSObjectProtocol?
    private var debounce: DispatchWorkItem?

    /// Se conectó, desconectó o reconfiguró un monitor (también al crear o quitar la virtual).
    var onChange: (() -> Void)?

    init() {
        observer = NotificationCenter.default.addObserver(forName: NSApplication.didChangeScreenParametersNotification,
                                                          object: nil, queue: .main) { [weak self] _ in
            guard let self else { return }
            // Al crear la virtual llegan varias notificaciones seguidas: se avisa una vez.
            self.debounce?.cancel()
            let w = DispatchWorkItem { [weak self] in self?.onChange?() }
            self.debounce = w
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.5, execute: w)
        }
    }

    /// La pantalla virtual de Tinybook (vendor "DU", ver VirtualDisplay).
    static func isVirtual(_ id: CGDirectDisplayID) -> Bool { CGDisplayVendorNumber(id) == 0x4455 }

    static func online() -> [CGDirectDisplayID] {
        var ids = [CGDirectDisplayID](repeating: 0, count: 16)
        var n: UInt32 = 0
        CGGetOnlineDisplayList(16, &ids, &n)
        return ids.prefix(Int(n)).filter { !isVirtual($0) }
    }

    static func isOnline(_ id: CGDirectDisplayID) -> Bool { online().contains(id) }

    /// La principal real: la del sistema si no hay virtual, si no la última que se vio.
    var main: CGDirectDisplayID {
        refresh()
        return Self.isOnline(mainReal) ? mainReal : (Self.online().first ?? CGMainDisplayID())
    }

    func name(_ id: CGDirectDisplayID) -> String {
        refresh()
        // La integrada se llama "Pantalla Retina integrada" o "Color LCD": en el selector basta con "MacBook".
        if CGDisplayIsBuiltin(id) != 0 { return "MacBook" }
        return names[id] ?? "Monitor"
    }

    /// Lugar del monitor en la disposición, sin contar el tiempo en que espeja la virtual.
    func frame(_ id: CGDirectDisplayID) -> CGRect {
        refresh()
        return frames[id] ?? CGDisplayBounds(id)
    }

    /// Si el monitor está espejando otra pantalla (la virtual).
    static func isMirroring(_ id: CGDirectDisplayID) -> Bool { CGDisplayMirrorsDisplay(id) != kCGNullDirectDisplay }

    func list() -> [MacDisplay] {
        refresh()
        let main = self.main
        let all = Self.online().map { id -> MacDisplay in
            let f = frame(id)
            return MacDisplay(id: Int(id), name: name(id), pt: Size(w: f.width, h: f.height),
                              main: id == main, builtin: CGDisplayIsBuiltin(id) != 0,
                              frame: Rect(x: f.minX, y: f.minY, w: f.width, h: f.height))
        }
        // La principal primero, después de izquierda a derecha como en la disposición de macOS.
        return all.sorted { a, b in a.main != b.main ? a.main : (a.frame?.x ?? 0) < (b.frame?.x ?? 0) }
    }

    private func refresh() {
        for s in NSScreen.screens {
            guard let n = s.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber else { continue }
            let id = CGDirectDisplayID(n.uint32Value)
            if !Self.isVirtual(id) { names[id] = s.localizedName }
        }
        for id in Self.online() where !Self.isMirroring(id) { frames[id] = CGDisplayBounds(id) }
        let m = CGMainDisplayID()
        if !Self.isVirtual(m) { mainReal = m }
    }
}
