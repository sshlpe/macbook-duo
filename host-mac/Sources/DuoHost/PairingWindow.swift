import AppKit
import CoreImage.CIFilterBuiltins
import DuoCore

/// Ventana para emparejar un teléfono: el QR, el enlace para copiar y la cuenta atrás. Igual que la de Windows
/// (host-win/internal/host/pairing.go). El código vence a los PAIR_CODE_TTL_S segundos o al cerrar la ventana; al
/// vencer, la ventana queda abierta y se genera otro ahí mismo.
final class PairingWindow: NSObject, NSWindowDelegate {
    var onClose: (() -> Void)?
    /// Genera otro código: el anterior deja de valer.
    var onRenew: (() -> (URL, PairingCode)?)?

    private static let accent = NSColor(srgbRed: 0xd9 / 255, green: 0x77 / 255, blue: 0x57 / 255, alpha: 1)
    private static let gray = NSColor(white: 0.18, alpha: 1)
    private let window: NSWindow
    private let qr = NSImageView()
    private let countdown = NSTextField(labelWithString: "")
    private let copyButton = NSButton(title: "Copiar el enlace", target: nil, action: nil)
    private let renewButton = NSButton(title: "Generar otro código", target: nil, action: nil)
    private var link: URL
    private var code: PairingCode
    private var timer: Timer?
    private var finished = false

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
        self.link = link
        self.code = code
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 440, height: 590),
                          styleMask: [.titled, .closable], backing: .buffered, defer: false)
        super.init()
        window.title = "Tinybook"
        window.appearance = NSAppearance(named: .darkAqua)
        window.backgroundColor = .black
        window.titlebarAppearsTransparent = true
        window.isReleasedWhenClosed = false
        window.delegate = self

        let title = Self.text("Emparejar un teléfono", size: 21, weight: .bold, color: .white)
        let intro = Self.text("En el teléfono, abre Tinybook desde la pantalla de inicio y escanea este código desde la app.",
                              size: 14, color: .secondaryLabelColor)
        let help = Self.text("¿No tienes la app? Abre el enlace en el navegador del teléfono, instálala (Compartir → Agregar a "
                             + "inicio, o el menú ⋮ → Instalar) y escanea desde ella.", size: 12, color: .tertiaryLabelColor)

        qr.imageScaling = .scaleNone
        let card = NSView()
        card.wantsLayer = true
        card.layer?.backgroundColor = NSColor.white.cgColor
        card.layer?.cornerRadius = 16
        card.addSubview(qr)
        qr.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            card.widthAnchor.constraint(equalToConstant: 290), card.heightAnchor.constraint(equalToConstant: 290),
            qr.centerXAnchor.constraint(equalTo: card.centerXAnchor), qr.centerYAnchor.constraint(equalTo: card.centerYAnchor),
        ])

        countdown.font = .monospacedDigitSystemFont(ofSize: 14, weight: .regular)
        countdown.textColor = .secondaryLabelColor
        for (b, action) in [(copyButton, #selector(copyLink)), (renewButton, #selector(renew))] {
            // Fondo propio: macOS solo tiñe los botones estándar con la ventana activa.
            b.isBordered = false
            b.wantsLayer = true
            b.layer?.cornerRadius = 10
            b.layer?.backgroundColor = Self.gray.cgColor
            b.font = .systemFont(ofSize: 14, weight: .semibold)
            b.contentTintColor = .white
            b.heightAnchor.constraint(equalToConstant: 38).isActive = true
            b.widthAnchor.constraint(equalToConstant: 166).isActive = true
            b.target = self
            b.action = action
        }
        let buttons = NSStackView(views: [copyButton, renewButton])
        buttons.spacing = 10

        setContent([title, intro, card, countdown, buttons, help])
        window.center()
        refresh()
    }

    func show() {
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
        timer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in self?.tick() }
    }

    func close() { window.close() }

    /// El teléfono quedó emparejado: lo dice y se cierra sola.
    func finish(device: String) {
        guard !finished else { return }
        finished = true
        timer?.invalidate()
        setContent([Self.text("✓", size: 44, weight: .bold, color: Self.accent),
                    Self.text("Listo", size: 21, weight: .bold, color: .white),
                    Self.text("\(device) quedó emparejado.", size: 14, color: .secondaryLabelColor)])
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.5) { [weak self] in self?.close() }
    }

    /// Bloque centrado en la ventana, que mantiene su tamaño.
    private func setContent(_ views: [NSView]) {
        let stack = NSStackView(views: views)
        stack.orientation = .vertical
        stack.alignment = .centerX
        stack.spacing = 14
        stack.translatesAutoresizingMaskIntoConstraints = false
        let root = NSView(frame: NSRect(x: 0, y: 0, width: 440, height: 590))
        root.addSubview(stack)
        NSLayoutConstraint.activate([
            root.widthAnchor.constraint(equalToConstant: 440), root.heightAnchor.constraint(equalToConstant: 590),
            stack.centerXAnchor.constraint(equalTo: root.centerXAnchor), stack.centerYAnchor.constraint(equalTo: root.centerYAnchor),
        ])
        window.contentView = root
    }

    private static func text(_ s: String, size: CGFloat, weight: NSFont.Weight = .regular, color: NSColor) -> NSTextField {
        let t = NSTextField(wrappingLabelWithString: s)
        t.font = .systemFont(ofSize: size, weight: weight)
        t.textColor = color
        t.alignment = .center
        t.isSelectable = false
        t.preferredMaxLayoutWidth = 376
        return t
    }

    /// Muestra el código actual.
    private func refresh() {
        qr.image = Self.qrImage(link.absoluteString, size: 266)
        copyButton.title = "Copiar el enlace"
        tick()
    }

    private func tick() {
        guard !finished, !code.used else { return } // usado: finish() llega al terminar la autenticación
        let left = Int(code.expires.timeIntervalSinceNow.rounded(.up))
        let expired = !code.isValid
        countdown.stringValue = expired ? "El código venció" : String(format: "Vence en %d:%02d", left / 60, left % 60)
        qr.superview?.alphaValue = expired ? 0.15 : 1
        copyButton.isEnabled = !expired
        copyButton.alphaValue = expired ? 0.5 : 1
        renewButton.layer?.backgroundColor = (expired ? Self.accent : Self.gray).cgColor
    }

    @objc private func renew() {
        guard let (link, code) = onRenew?() else { return }
        self.link = link
        self.code = code
        refresh()
    }

    @objc private func copyLink() {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(link.absoluteString, forType: .string)
        copyButton.title = "Copiado"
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
