import AppKit
import ApplicationServices
import DuoCore

/// Lleva las ventanas de un monitor secundario a la pantalla virtual que lo reemplaza, y las devuelve al
/// soltarlo. Hace falta porque macOS solo pasa solo el escritorio de la pantalla *principal* a la virtual que
/// la espeja; el de un monitor secundario queda oculto y la virtual estrena uno vacío (medido con
/// `DuoDisplayProbe --multi`, macOS 26.6). Lo que sí funciona, también medido:
/// - Una ventana movida a la virtual *después* de armar el espejo se queda en ella.
/// - Una ventana del monitor que va a espejar hay que sacarla *antes* (a la principal): si no, queda en el
///   escritorio oculto de ese monitor.
/// - Al deshacer el espejo la virtual sigue como pantalla extendida con sus ventanas, y se pueden devolver.
/// Se mueve solo el escritorio visible del monitor; las apps en pantalla completa no se tocan.
/// Usa Accesibilidad (el mismo permiso que el teclado y el mouse).
final class WindowMover {
    struct Win {
        let ax: AXUIElement
        let id: CGWindowID
        let frame: CGRect // en coordenadas globales de CG (origen arriba a la izquierda)
    }

    /// Lugar original de las ventanas traídas desde el monitor reemplazado, *relativo a su origen*: la
    /// disposición de macOS se corre cada vez que la virtual cambia de ancho, así que el punto absoluto no sirve.
    private var home: [CGWindowID: CGRect] = [:]

    /// Ventanas normales (capa 0) de otras apps cuyo centro cae en `rect`.
    func windows(in rect: CGRect) -> [Win] {
        guard AXIsProcessTrusted() else { duoLog("ventanas: falta el permiso de Accesibilidad"); return [] }
        let info = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
        let me = ProcessInfo.processInfo.processIdentifier
        var byPid: [pid_t: [CGWindowID: CGRect]] = [:]
        for w in info {
            guard (w[kCGWindowLayer as String] as? Int) == 0,
                  let pid = w[kCGWindowOwnerPID as String] as? pid_t, pid != me,
                  let num = w[kCGWindowNumber as String] as? CGWindowID,
                  let bd = w[kCGWindowBounds as String] as? NSDictionary,
                  let r = CGRect(dictionaryRepresentation: bd), r.width > 40, r.height > 40,
                  rect.contains(CGPoint(x: r.midX, y: r.midY)) else { continue }
            byPid[pid, default: [:]][num] = r
        }
        var out: [Win] = []
        for (pid, wins) in byPid {
            let app = AXUIElementCreateApplication(pid)
            AXUIElementSetMessagingTimeout(app, 0.3) // una app colgada no debe trabar el cambio de pantalla
            var list: CFTypeRef?
            guard AXUIElementCopyAttributeValue(app, kAXWindowsAttribute as CFString, &list) == .success,
                  let axWins = list as? [AXUIElement] else { continue }
            for ax in axWins {
                var id: CGWindowID = 0
                guard _AXUIElementGetWindow(ax, &id) == .success, let f = wins[id] else { continue }
                out.append(Win(ax: ax, id: id, frame: f))
            }
        }
        return out
    }

    /// Antes de que `monitor` pase a espejar la virtual: guarda dónde estaban sus ventanas y las saca a la
    /// pantalla principal (si se quedan, terminan en el escritorio oculto del monitor).
    /// `remember`: la primera vez (vienen del monitor), no al recrear la virtual al rotar.
    func evacuate(_ wins: [Win], from monitor: CGRect, to main: CGDirectDisplayID, remember: Bool) {
        if remember { for w in wins where home[w.id] == nil { home[w.id] = w.frame.offsetBy(dx: -monitor.minX, dy: -monitor.minY) } }
        let dst = Self.usable(main)
        for w in wins { place(w, from: monitor, to: dst) }
        if !wins.isEmpty { duoLog("ventanas: \(wins.count) sacadas del monitor antes del espejo") }
    }

    /// Con el espejo ya armado: lleva las ventanas a la virtual, en la misma posición relativa que tenían en
    /// `source` (el monitor o la virtual anterior).
    func bring(_ wins: [Win], from source: CGRect, to virtual: CGDirectDisplayID) {
        let dst = Self.usable(virtual)
        for w in wins { place(w, from: source, to: dst) }
        if !wins.isEmpty { duoLog("ventanas: \(wins.count) llevadas a la pantalla virtual") }
    }

    /// Con el espejo ya deshecho: devuelve al monitor las ventanas que están en la virtual. Las que vinieron
    /// de él vuelven a su lugar exacto; las abiertas durante la sesión, a la misma posición relativa.
    func giveBack(_ wins: [Win], from virtual: CGRect, to monitor: CGDirectDisplayID) {
        let dst = Self.usable(monitor), mb = CGDisplayBounds(monitor)
        for w in wins {
            if let h = home[w.id]?.offsetBy(dx: mb.minX, dy: mb.minY), mb.intersects(h) { set(w.ax, h) }
            else { place(w, from: virtual, to: dst) }
        }
        if !wins.isEmpty { duoLog("ventanas: \(wins.count) devueltas al monitor") }
        home.removeAll()
    }

    func forget() { home.removeAll() }

    // MARK: -

    /// Misma posición relativa dentro de `dst`; si la ventana no cabe, se achica.
    private func place(_ w: Win, from src: CGRect, to dst: CGRect) {
        let f = w.frame
        let size = CGSize(width: min(f.width, dst.width), height: min(f.height, dst.height))
        func rel(_ v: CGFloat, _ lo: CGFloat, _ span: CGFloat, _ len: CGFloat) -> CGFloat {
            span > len ? min(max((v - lo) / (span - len), 0), 1) : 0
        }
        let rx = rel(f.minX, src.minX, src.width, f.width), ry = rel(f.minY, src.minY, src.height, f.height)
        let origin = CGPoint(x: dst.minX + rx * (dst.width - size.width), y: dst.minY + ry * (dst.height - size.height))
        set(w.ax, CGRect(origin: origin, size: size))
    }

    /// Tamaño, posición y tamaño otra vez: algunas apps recortan el tamaño a la pantalla en la que están.
    /// El tamaño puede fallar sin problema (ventanas de tamaño fijo); la posición no.
    private func set(_ ax: AXUIElement, _ r: CGRect) {
        var size = r.size, origin = r.origin
        if let v = AXValueCreate(.cgSize, &size) { AXUIElementSetAttributeValue(ax, kAXSizeAttribute as CFString, v) }
        var e = AXError.failure
        if let v = AXValueCreate(.cgPoint, &origin) { e = AXUIElementSetAttributeValue(ax, kAXPositionAttribute as CFString, v) }
        if let v = AXValueCreate(.cgSize, &size) { AXUIElementSetAttributeValue(ax, kAXSizeAttribute as CFString, v) }
        if e != .success { duoLog("ventanas: no se pudo mover a \(r) (AX \(e.rawValue))") }
    }

    /// La zona de la pantalla sin la barra de menús ni el Dock, en coordenadas de CG.
    static func usable(_ id: CGDirectDisplayID) -> CGRect {
        let b = CGDisplayBounds(id)
        guard let s = NSScreen.screens.first(where: {
            ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == id
        }) else { return b }
        let f = s.frame, v = s.visibleFrame
        return CGRect(x: b.minX + (v.minX - f.minX), y: b.minY + (f.maxY - v.maxY),
                      width: v.width, height: v.height)
    }
}

/// Privada pero estable desde 10.x (la usan Rectangle, yabai y Hammerspoon): el CGWindowID de una ventana de AX.
@_silgen_name("_AXUIElementGetWindow")
private func _AXUIElementGetWindow(_ element: AXUIElement, _ id: UnsafeMutablePointer<CGWindowID>) -> AXError
