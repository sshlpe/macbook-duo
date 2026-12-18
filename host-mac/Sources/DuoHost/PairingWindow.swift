import AppKit
import CoreImage.CIFilterBuiltins
import DuoCore

/// Ventana "Emparejar dispositivo": QR con el enlace de pairing, el enlace para copiar y la cuenta atrás.
/// El código vence a los PAIR_CODE_TTL_S segundos o al cerrar la ventana.
final class PairingWindow: NSObject, NSWindowDelegate {
    var onClose: (() -> Void)?

    private let window: NSWindow
    private let countdown = NSTextField(labelWithString: "")
    private let code: PairingCode
    private var timer: Timer?

    /// El payload va en el fragmento (#), que el navegador nunca envía al servidor.
    static func link(server: URL, identity: HostIdentity, code: PairingCode, hostName: String) -> URL {
        let payload: [String: Any] = ["v": 1, "m": identity.macId, "s": identity.roomSecret, "c": code.code, "n": hostName]
        let json = try! JSONSerialization.data(withJSONObject: payload, options: [.sortedKeys])
        var comps = URLComponents(url: server, resolvingAgainstBaseURL: false)!
        comps.path = "/"
        comps.fragment = "pair=" + json.base64URL
        return comps.url!
    }

    init(link: URL, code: PairingCode) {
        self.code = code
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 420, height: 560),
                          styleMask: [.titled, .closable], backing: .buffered, defer: false)
        super.init()
        window.title = "Emparejar dispositivo"
        window.isReleasedWhenClosed = false
        window.delegate = self
        window.center()

        let qr = NSImageView(image: Self.qrImage(link.absoluteString, size: 320))
        qr.imageScaling = .scaleNone

        let steps = NSTextField(wrappingLabelWithString:
            "1. En el Duo, abre la app MacBook Duo instalada en la pantalla de inicio.\n"
            + "2. Toca «Emparejar» y escanea este código desde la app (no con la Cámara: la app instalada no comparte datos con Safari).\n"
            + "3. Si no puedes escanear, toca «Copiar enlace» y pégalo en la app.")
        steps.font = .systemFont(ofSize: 12.5)

        let copy = NSButton(title: "Copiar enlace", target: self, action: #selector(copyLink))
        copy.bezelStyle = .rounded
        copy.identifier = NSUserInterfaceItemIdentifier(link.absoluteString)

        countdown.font = .monospacedDigitSystemFont(ofSize: 13, weight: .medium)
        countdown.textColor = .secondaryLabelColor

        let codeLabel = NSTextField(labelWithString: "Código: \(code.code)")
        codeLabel.font = .monospacedDigitSystemFont(ofSize: 15, weight: .semibold)

        let stack = NSStackView(views: [qr, codeLabel, steps, copy, countdown])
        stack.orientation = .vertical
        stack.alignment = .centerX
        stack.spacing = 12
        stack.edgeInsets = NSEdgeInsets(top: 20, left: 24, bottom: 20, right: 24)
        steps.preferredMaxLayoutWidth = 372
        window.contentView = stack
    }

    func show() {
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
        tick()
        timer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in self?.tick() }
    }

    func close() { window.close() }

    private func tick() {
        let left = Int(code.expires.timeIntervalSinceNow.rounded(.up))
        if !code.isValid {
            countdown.stringValue = code.used ? "Emparejado ✓" : "Código vencido"
            timer?.invalidate()
            DispatchQueue.main.asyncAfter(deadline: .now() + (code.used ? 1.5 : 3)) { [weak self] in self?.close() }
            return
        }
        countdown.stringValue = String(format: "Vence en %d:%02d", left / 60, left % 60)
    }

    @objc private func copyLink(_ sender: NSButton) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(sender.identifier?.rawValue ?? "", forType: .string)
        sender.title = "Copiado"
    }

    func windowWillClose(_ notification: Notification) {
        timer?.invalidate()
        onClose?()
    }

    private static func qrImage(_ text: String, size: CGFloat) -> NSImage {
        let f = CIFilter.qrCodeGenerator()
        f.message = Data(text.utf8)
        f.correctionLevel = "M"
        guard let out = f.outputImage else { return NSImage() }
        let scaled = out.transformed(by: CGAffineTransform(scaleX: size / out.extent.width, y: size / out.extent.height))
        let rep = NSCIImageRep(ciImage: scaled)
        let img = NSImage(size: rep.size)
        img.addRepresentation(rep)
        return img
    }
}
