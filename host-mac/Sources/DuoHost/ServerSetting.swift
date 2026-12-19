import AppKit
import DuoCore

/// La URL del Worker de Cloudflare (el de quien instala la app: `cd cloud && npm run deploy` la imprime).
enum ServerSetting {
    /// https, o localhost para desarrollo. Sin ruta ni barra final.
    static func parse(_ raw: String) -> URL? {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        while s.hasSuffix("/") { s.removeLast() }
        if !s.contains("://") { s = "https://" + s }
        guard let u = URL(string: s), let host = u.host, !host.isEmpty,
              u.scheme == "https" || host == "127.0.0.1" || host == "localhost" else { return nil }
        return u
    }

    /// Diálogo para escribir la URL. nil si se cancela.
    static func ask(current: URL? = nil, message: String? = nil) -> URL? {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.messageText = "¿Cuál es tu servidor de MacBook Duo?"
        alert.informativeText = message ?? """
            Es la URL de tu Worker de Cloudflare, la que muestra `npm run deploy` en la carpeta cloud/ \
            (por ejemplo https://macbook-duo.tu-usuario.workers.dev). Ver README → Instalar.
            """
        let field = NSTextField(frame: NSRect(x: 0, y: 0, width: 360, height: 24))
        field.placeholderString = "https://macbook-duo.tu-usuario.workers.dev"
        field.stringValue = current?.absoluteString ?? ""
        alert.accessoryView = field
        alert.addButton(withTitle: "Guardar")
        alert.addButton(withTitle: "Cancelar")
        alert.window.initialFirstResponder = field
        while alert.runModal() == .alertFirstButtonReturn {
            if let u = parse(field.stringValue) { return u }
            alert.informativeText = "Esa URL no sirve: tiene que ser https (por ejemplo https://macbook-duo.tu-usuario.workers.dev)."
        }
        return nil
    }
}
