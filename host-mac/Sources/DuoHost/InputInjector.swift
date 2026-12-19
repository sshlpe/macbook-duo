import AppKit
import CoreGraphics
import DuoCore

/// Convierte los mensajes `input` y `motion` en eventos de mouse de macOS (CGEvent, nivel N1 de
/// gestos-y-comandos.md). Requiere el permiso de Accesibilidad.
///
/// Coordenadas: `x, y` normalizados [0,1] sobre la pantalla transmitida; deltas en puntos del Mac.
/// Scroll: `dx, dy` es cuánto se mueve el contenido (sigue al dedo, como el scroll natural).
final class InputInjector {
    private let source = CGEventSource(stateID: .hidSystemState)
    private(set) var displayID: CGDirectDisplayID
    private var pos: CGPoint
    private var held: Set<ButtonB> = []
    private var lastClicks: [ButtonB: Int] = [:]

    /// Última posición que inyectamos y cuándo. Sirve para no "corregir" al viewer con un eco de nuestro
    /// propio movimiento, y para detectar que alguien movió el mouse físico del Mac.
    private(set) var lastInjected: CGPoint
    private(set) var lastInjectedAt = Date.distantPast

    private var scrollRemainder = CGPoint.zero
    private var momentumActive = false
    private var momentumEnd: DispatchWorkItem?

    init(displayID: CGDirectDisplayID = CGMainDisplayID()) {
        self.displayID = displayID
        let here = CGEvent(source: nil)?.location ?? .zero
        pos = here
        lastInjected = here
    }

    var bounds: CGRect { CGDisplayBounds(displayID) }

    /// Cambia la pantalla controlada (E4: la virtual cambia de ID con cada tamaño). La posición se
    /// relee del sistema y se lleva dentro de la pantalla nueva.
    func retarget(_ id: CGDirectDisplayID) {
        displayID = id
        pos = clamp(CGEvent(source: nil)?.location ?? pos)
        lastInjected = pos
    }

    static var isTrusted: Bool { AXIsProcessTrusted() }

    /// Muestra el aviso del sistema para conceder Accesibilidad (solo aparece si falta).
    static func requestTrust() {
        let opts = [kAXTrustedCheckOptionPrompt.takeUnretainedValue() as String: true] as CFDictionary
        _ = AXIsProcessTrustedWithOptions(opts)
    }

    // MARK: entrada

    func handle(_ msg: MotionMessage) {
        switch msg {
        case .move(let m): moveBy(CGPoint(x: m.dx, y: m.dy))
        case .moveTo(let m): moveTo(normalized: CGPoint(x: m.x, y: m.y))
        case .scroll(let m): scroll(dx: m.dx, dy: m.dy, phase: m.phase)
        case .unknown: break
        }
    }

    func handle(_ msg: InputMessage) {
        switch msg {
        case .pointerSync(let m):
            let p = point(normalized: CGPoint(x: m.x, y: m.y))
            if hypot(p.x - pos.x, p.y - pos.y) > 0.5 { moveTo(normalized: CGPoint(x: m.x, y: m.y)) }
        case .button(let m): button(m.b, down: m.down, clicks: m.clicks)
        case .releaseAll: releaseAll()
        default: break // teclado, atajos y gestos: E3 y E5
        }
    }

    // MARK: puntero

    private func point(normalized n: CGPoint) -> CGPoint {
        let b = bounds
        return CGPoint(x: b.minX + min(max(n.x, 0), 1) * b.width, y: b.minY + min(max(n.y, 0), 1) * b.height)
    }

    private func clamp(_ p: CGPoint) -> CGPoint {
        let b = bounds
        return CGPoint(x: min(max(p.x, b.minX), b.maxX - 1), y: min(max(p.y, b.minY), b.maxY - 1))
    }

    private func moveTo(normalized n: CGPoint) {
        let target = point(normalized: n)
        moveBy(CGPoint(x: target.x - pos.x, y: target.y - pos.y))
    }

    private func moveBy(_ d: CGPoint) {
        let next = clamp(CGPoint(x: pos.x + d.x, y: pos.y + d.y))
        let real = CGPoint(x: next.x - pos.x, y: next.y - pos.y)
        pos = next
        let type: CGEventType, btn: CGMouseButton
        if held.contains(.left) { type = .leftMouseDragged; btn = .left }
        else if held.contains(.right) { type = .rightMouseDragged; btn = .right }
        else if held.contains(.middle) { type = .otherMouseDragged; btn = .center }
        else { type = .mouseMoved; btn = .left }
        guard let ev = CGEvent(mouseEventSource: source, mouseType: type, mouseCursorPosition: pos, mouseButton: btn) else { return }
        // Algunas apps (juegos, Figma, el arrastre de ventanas) leen el delta y no la posición.
        ev.setIntegerValueField(.mouseEventDeltaX, value: Int64(real.x.rounded()))
        ev.setIntegerValueField(.mouseEventDeltaY, value: Int64(real.y.rounded()))
        ev.post(tap: .cghidEventTap)
        markInjected()
    }

    private func button(_ b: ButtonB, down: Bool, clicks: Int) {
        let type: CGEventType, btn: CGMouseButton
        switch (b, down) {
        case (.left, true): type = .leftMouseDown; btn = .left
        case (.left, false): type = .leftMouseUp; btn = .left
        case (.right, true): type = .rightMouseDown; btn = .right
        case (.right, false): type = .rightMouseUp; btn = .right
        case (.middle, true): type = .otherMouseDown; btn = .center
        case (.middle, false): type = .otherMouseUp; btn = .center
        }
        // Un "up" sin "down" previo se ignora: evita clics fantasma si se perdió el estado.
        if !down && !held.contains(b) { return }
        if down { held.insert(b) } else { held.remove(b) }
        let n = down ? max(1, min(clicks, 3)) : (lastClicks[b] ?? 1)
        if down { lastClicks[b] = n }
        guard let ev = CGEvent(mouseEventSource: source, mouseType: type, mouseCursorPosition: pos, mouseButton: btn) else { return }
        // El contador de clics lo decide el viewer: así el doble clic no espera a confirmar el primero.
        ev.setIntegerValueField(.mouseEventClickState, value: Int64(n))
        if b == .middle { ev.setIntegerValueField(.mouseEventButtonNumber, value: 2) }
        ev.post(tap: .cghidEventTap)
        markInjected()
    }

    func releaseAll() {
        for b in held { button(b, down: false, clicks: 1) }
        held.removeAll()
        if momentumActive { postScroll(dx: 0, dy: 0, phase: 0, momentum: 3); momentumActive = false }
    }

    private func markInjected() {
        lastInjected = pos
        lastInjectedAt = Date()
    }

    /// El mouse del Mac se movió por otro lado (mouse físico, una app): adoptamos esa posición.
    func adoptSystemPosition(_ p: CGPoint) {
        pos = p
        lastInjected = p
    }

    // MARK: scroll con fases (lo que hace que Safari rebote, Finder deslice y funcione atrás/adelante)

    private func scroll(dx: Double, dy: Double, phase: ScrollPhase) {
        switch phase {
        case .began:
            if momentumActive { endMomentum() }
            scrollRemainder = .zero
            postScroll(dx: dx, dy: dy, phase: 1, momentum: 0)
        case .changed:
            postScroll(dx: dx, dy: dy, phase: 2, momentum: 0)
        case .ended:
            postScroll(dx: dx, dy: dy, phase: 4, momentum: 0)
        case .momentum:
            // La inercia la calcula el viewer (a 60–120 Hz). Aquí solo se marcan inicio, continuación y fin:
            // el fin llega solo cuando dejan de llegar eventos de inercia.
            postScroll(dx: dx, dy: dy, phase: 0, momentum: momentumActive ? 2 : 1)
            momentumActive = true
            momentumEnd?.cancel()
            let w = DispatchWorkItem { [weak self] in self?.endMomentum() }
            momentumEnd = w
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.12, execute: w)
        }
    }

    private func endMomentum() {
        momentumEnd?.cancel()
        guard momentumActive else { return }
        momentumActive = false
        postScroll(dx: 0, dy: 0, phase: 0, momentum: 3)
    }

    /// phase: 1 began, 2 changed, 4 ended (kCGScrollPhase). momentum: 1 begin, 2 continue, 3 end.
    private func postScroll(dx: Double, dy: Double, phase: Int64, momentum: Int64) {
        // Los eventos de rueda son enteros: se acumula el resto para no perder movimiento lento.
        let tx = dx + scrollRemainder.x, ty = dy + scrollRemainder.y
        let ix = tx.rounded(.towardZero), iy = ty.rounded(.towardZero)
        scrollRemainder = CGPoint(x: tx - ix, y: ty - iy)
        guard let ev = CGEvent(scrollWheelEvent2Source: source, units: .pixel, wheelCount: 2,
                               wheel1: Int32(iy), wheel2: Int32(ix), wheel3: 0) else { return }
        ev.location = pos
        ev.setIntegerValueField(.scrollWheelEventIsContinuous, value: 1)
        ev.setIntegerValueField(.scrollWheelEventScrollPhase, value: phase)
        ev.setIntegerValueField(.scrollWheelEventMomentumPhase, value: momentum)
        ev.post(tap: .cghidEventTap)
    }
}

/// Forma del cursor del sistema, para dibujarlo en el teléfono sin esperar al video. El cursor del sistema
/// viene escalado (tamaño de cursor de Accesibilidad, pantalla Retina) y en macOS 26 `NSCursor.arrow`/`.iBeam`
/// informan tamaño 0, así que no se compara el tamaño: se compara la forma normalizada, es decir dónde cae
/// el punto activo dentro de la imagen y la proporción de la imagen. Medido: flecha (5,5) en 28×40,
/// I-beam (4,9) en 9×18, mano (13,8) en 32×32.
enum CursorShape {
    /// (x del punto activo / ancho, y / alto, alto / ancho)
    private static let refs: [(String, Double, Double, Double)] = [
        ("arrow", 0.18, 0.125, 1.43),
        ("ibeam", 0.44, 0.5, 2.0),
        ("hand", 0.41, 0.25, 1.0),
        ("openhand", 0.5, 0.53, 1.0),
        ("resize-ew", 0.5, 0.5, 0.8),
        ("resize-ns", 0.5, 0.5, 1.17),
    ]

    static func current() -> String {
        guard let c = NSCursor.currentSystem else { return "arrow" }
        let s = c.image.size
        guard s.width > 0, s.height > 0 else { return "arrow" }
        let f = (Double(c.hotSpot.x / s.width), Double(c.hotSpot.y / s.height), Double(s.height / s.width))
        var best = ("arrow", Double.infinity)
        for (name, x, y, a) in refs {
            let d = abs(f.0 - x) + abs(f.1 - y) + abs(f.2 - a) * 0.5
            if d < best.1 { best = (name, d) }
        }
        return best.1 < 0.2 ? best.0 : "arrow"
    }
}
