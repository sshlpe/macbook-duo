import AppKit
import DuoCore

/// Prueba de latencia de punta a punta (`latency.probe`): un cuadro en la esquina de arriba a la izquierda de
/// la pantalla transmitida que el teléfono hace cambiar de negro a blanco. El teléfono mide cuánto tarda en
/// ver el cambio en el video: red de ida + dibujo + captura + encode + red de vuelta + buffer + decode.
/// La ventana está encima de todo (también de la barra de menú), no recibe clics y existe solo durante la prueba.
final class LatencyMarker {
    static let size: CGFloat = 40 // pt: en el video ~80 px, de sobra para muestrear el centro
    private var window: NSWindow?

    func handle(_ m: LatencyProbe, display: CGDirectDisplayID) {
        switch m.phase {
        case .start: show(on: display); paint(white: false)
        case .flip: if window == nil { show(on: display) }; paint(white: m.id % 2 == 1)
        case .stop: window?.orderOut(nil); window = nil
        }
    }

    private func show(on display: CGDirectDisplayID) {
        // Coordenadas de Cocoa: origen abajo a la izquierda de la pantalla principal.
        let b = CGDisplayBounds(display), mainH = CGDisplayBounds(CGMainDisplayID()).height
        let frame = NSRect(x: b.minX, y: mainH - b.minY - Self.size, width: Self.size, height: Self.size)
        let w = window ?? NSWindow(contentRect: frame, styleMask: .borderless, backing: .buffered, defer: false)
        w.setFrame(frame, display: false)
        w.level = .screenSaver
        w.isOpaque = true
        w.hasShadow = false
        w.ignoresMouseEvents = true
        w.isReleasedWhenClosed = false
        w.collectionBehavior = [.canJoinAllSpaces, .stationary, .fullScreenAuxiliary, .ignoresCycle]
        w.orderFrontRegardless()
        window = w
    }

    private func paint(white: Bool) {
        guard let w = window else { return }
        w.backgroundColor = white ? .white : .black
        w.displayIfNeeded()
    }
}
