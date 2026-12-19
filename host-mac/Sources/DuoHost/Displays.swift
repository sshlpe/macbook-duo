import AppKit
import DuoCore

/// Los monitores reales del Mac, para el selector de pantalla del teléfono (`display.list`).
///
/// Mientras la pantalla virtual ("A la medida") está activa, los monitores reales la espejan: siguen online
/// pero no aparecen en `NSScreen.screens` ni son la principal. Por eso los nombres y cuál era la principal se
/// recuerdan de la última vez que se vieron sin espejo.
final class Displays {
    private var names: [CGDirectDisplayID: String] = [:]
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

    /// La pantalla virtual de MacBook Duo (vendor "DU", ver VirtualDisplay).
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
        return names[id] ?? (CGDisplayIsBuiltin(id) != 0 ? "Pantalla integrada" : "Monitor")
    }

    func list() -> [MacDisplay] {
        refresh()
        let main = self.main
        let all = Self.online().map { id -> MacDisplay in
            let m = CGDisplayCopyDisplayMode(id)
            return MacDisplay(id: Int(id), name: name(id), pt: Size(w: Double(m?.width ?? 0), h: Double(m?.height ?? 0)),
                              main: id == main, builtin: CGDisplayIsBuiltin(id) != 0)
        }
        // La principal primero, después de izquierda a derecha como en la disposición de macOS.
        return all.sorted { a, b in a.main != b.main ? a.main : CGDisplayBounds(CGDirectDisplayID(a.id)).minX < CGDisplayBounds(CGDirectDisplayID(b.id)).minX }
    }

    private func refresh() {
        for s in NSScreen.screens {
            guard let n = s.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber else { continue }
            let id = CGDirectDisplayID(n.uint32Value)
            if !Self.isVirtual(id) { names[id] = s.localizedName }
        }
        let m = CGMainDisplayID()
        if !Self.isVirtual(m) { mainReal = m }
    }
}
