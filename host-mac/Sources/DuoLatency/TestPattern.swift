import AppKit
import QuartzCore
import DuoCore

/// Ventana de prueba a pantalla completa: texto con carga (scroll o escritura) y un cuadro central que
/// alterna negro/blanco con cada ping del Duo. El receptor mide cuándo aparece el color en el video.
final class TestPattern {
    private let window: PatternWindow
    private let view: PatternView

    init(load: Config.Load, code: String) {
        let frame = NSScreen.main?.frame ?? NSRect(x: 0, y: 0, width: 1440, height: 900)
        view = PatternView(frame: frame, load: load, code: code)
        window = PatternWindow(contentRect: frame, styleMask: .borderless, backing: .buffered, defer: false)
        window.contentView = view
        window.level = .floating
        window.isOpaque = true
        window.backgroundColor = .black
        window.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
    }

    func show() {
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
        view.startAnimating()
    }

    func flash(white: Bool) { view.setFlash(white: white) }
    func setStatus(_ text: String) { view.status = text }
}

private final class PatternWindow: NSWindow {
    override var canBecomeKey: Bool { true }
    override func keyDown(with event: NSEvent) {
        if event.keyCode == 53 { NSApp.terminate(nil) } else { super.keyDown(with: event) }
    }
}

private final class PatternView: NSView {
    var status = "Esperando al Duo…" { didSet { statusLabel.stringValue = status } }

    private let load: Config.Load
    private let flashLayer = CALayer()
    private let statusLabel = NSTextField(labelWithString: "")
    private var timer: Timer?
    private let t0 = CACurrentMediaTime()
    private let lines: [String]
    private let colors: [NSColor] = [
        NSColor(red: 0.79, green: 0.82, blue: 0.85, alpha: 1), NSColor(red: 0.47, green: 0.75, blue: 1, alpha: 1),
        NSColor(red: 1, green: 0.48, blue: 0.45, alpha: 1), NSColor(red: 0.82, green: 0.66, blue: 1, alpha: 1),
        NSColor(red: 0.49, green: 0.91, blue: 0.53, alpha: 1),
    ]
    private let font = NSFont.monospacedSystemFont(ofSize: 13, weight: .regular)
    private let lineHeight: CGFloat = 17

    init(frame: NSRect, load: Config.Load, code: String) {
        self.load = load
        let words = "const let function return await async import export class extends if else for while switch case break continue try catch finally throw new this super typeof instanceof".split(separator: " ")
        lines = (0..<400).map { i in
            String(format: "%4d  ", i) + (0..<14).map { _ in String(words.randomElement()!) }.joined(separator: " ")
        }
        super.init(frame: frame)
        wantsLayer = true
        layer?.backgroundColor = NSColor.black.cgColor

        let side = frame.insetBy(dx: frame.width * 0.35, dy: frame.height * 0.35)
        flashLayer.frame = side
        flashLayer.backgroundColor = NSColor.black.cgColor
        flashLayer.borderColor = NSColor(red: 0.3, green: 0.64, blue: 1, alpha: 1).cgColor
        flashLayer.borderWidth = 4
        layer?.addSublayer(flashLayer)

        let panel = NSTextField(labelWithString: "Código para el Duo: \(code)    ·    Esc para salir")
        panel.font = .monospacedSystemFont(ofSize: 22, weight: .bold)
        panel.textColor = NSColor(red: 0.3, green: 0.64, blue: 1, alpha: 1)
        panel.drawsBackground = true
        panel.backgroundColor = NSColor(white: 0.1, alpha: 0.92)
        panel.frame = NSRect(x: 24, y: frame.height - 70, width: 760, height: 34)
        addSubview(panel)

        statusLabel.font = .systemFont(ofSize: 15, weight: .medium)
        statusLabel.textColor = .white
        statusLabel.drawsBackground = true
        statusLabel.backgroundColor = NSColor(white: 0.1, alpha: 0.92)
        statusLabel.frame = NSRect(x: 24, y: frame.height - 104, width: 760, height: 24)
        statusLabel.stringValue = status
        addSubview(statusLabel)
    }

    required init?(coder: NSCoder) { fatalError() }

    func startAnimating() {
        guard load != .off else { return }
        let t = Timer(timeInterval: 1.0 / 60, repeats: true) { [weak self] _ in
            guard let self else { return }
            if self.load == .scroll { self.needsDisplay = true }
            else { self.setNeedsDisplay(self.typingRect) }
        }
        RunLoop.main.add(t, forMode: .common)
        timer = t
    }

    func setFlash(white: Bool) {
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        flashLayer.backgroundColor = (white ? NSColor.white : NSColor.black).cgColor
        CATransaction.commit()
    }

    override var isFlipped: Bool { true }

    private var typingRow: Int { Int(bounds.height * 0.8 / lineHeight) }
    private var typingRect: NSRect { NSRect(x: 0, y: CGFloat(typingRow) * lineHeight, width: bounds.width, height: lineHeight + 4) }

    override func draw(_ dirtyRect: NSRect) {
        let t = CACurrentMediaTime() - t0
        switch load {
        case .off:
            NSColor.black.setFill(); dirtyRect.fill()
        case .scroll:
            let speed = 120.0 // pt/s, como el spike en navegador
            let offset = CGFloat((t * speed).truncatingRemainder(dividingBy: Double(lineHeight)))
            let first = Int(t * speed / Double(lineHeight))
            NSColor(hue: CGFloat((t / 0.04 / 360).truncatingRemainder(dividingBy: 1)), saturation: 0.25, brightness: 0.12, alpha: 1).setFill()
            dirtyRect.fill()
            var y = -offset, i = first
            while y < bounds.height {
                drawLine(lines[i % lines.count], y: y, color: colors[i % colors.count])
                y += lineHeight; i += 1
            }
        case .type:
            NSColor(red: 0.05, green: 0.07, blue: 0.09, alpha: 1).setFill()
            dirtyRect.fill()
            var y: CGFloat = 0, i = 0
            while y < bounds.height {
                if i != typingRow, NSRect(x: 0, y: y, width: bounds.width, height: lineHeight).intersects(dirtyRect) {
                    drawLine(lines[i % lines.count], y: y, color: colors[i % colors.count])
                }
                y += lineHeight; i += 1
            }
            let text = lines[(Int(t / 6) + 7) % lines.count]
            let shown = String(text.prefix(Int(t.truncatingRemainder(dividingBy: 6) / 0.09))) + (Int(t * 2) % 2 == 1 ? "▍" : " ")
            NSColor(red: 0.09, green: 0.11, blue: 0.13, alpha: 1).setFill()
            typingRect.fill()
            drawLine(shown, y: CGFloat(typingRow) * lineHeight, color: .white)
        }
    }

    private func drawLine(_ s: String, y: CGFloat, color: NSColor) {
        (s as NSString).draw(at: NSPoint(x: 12, y: y), withAttributes: [.font: font, .foregroundColor: color])
    }
}
