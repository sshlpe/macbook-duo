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

    /// El código de invitación guardado: el Worker lo pide solo la primera vez que este Mac se registra.
    /// DUO_INVITE (desarrollo) tiene prioridad y no se guarda.
    static var invite: String {
        ProcessInfo.processInfo.environment["DUO_INVITE"] ?? UserDefaults.standard.string(forKey: "invite") ?? ""
    }

    /// Diálogo para escribir la URL y el código de invitación. Comprueba el código contra el servidor antes de
    /// aceptar y lo guarda. nil si se cancela.
    static func ask(current: URL? = nil, message: String? = nil) -> URL? {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.messageText = "¿Cuál es tu servidor de Tinybook?"
        let intro = message ?? """
            Es la URL de tu Worker de Cloudflare, la que muestra `npm run deploy` en la carpeta cloud/ \
            (por ejemplo https://macbook-duo.tu-usuario.workers.dev). Ver README → Instalar.
            """
        alert.informativeText = intro + "\n\nSi te dieron un código de invitación, escríbelo también."
        let field = NSTextField(frame: NSRect(x: 0, y: 30, width: 360, height: 24))
        field.placeholderString = "https://macbook-duo.tu-usuario.workers.dev"
        field.stringValue = current?.absoluteString ?? ""
        let code = NSTextField(frame: NSRect(x: 0, y: 0, width: 360, height: 24))
        code.placeholderString = "Código de invitación (si te dieron uno)"
        code.stringValue = UserDefaults.standard.string(forKey: "invite") ?? ""
        let box = NSView(frame: NSRect(x: 0, y: 0, width: 360, height: 54))
        box.addSubview(field)
        box.addSubview(code)
        alert.accessoryView = box
        alert.addButton(withTitle: "Guardar")
        alert.addButton(withTitle: "Cancelar")
        alert.window.initialFirstResponder = field
        while alert.runModal() == .alertFirstButtonReturn {
            // El enlace de /descargar trae el código adentro: https://…workers.dev/#invite=CÓDIGO
            var raw = field.stringValue
            if let r = raw.range(of: "#invite=") {
                let inv = String(raw[r.upperBound...]).trimmingCharacters(in: .whitespacesAndNewlines)
                raw = String(raw[..<r.lowerBound])
                if code.stringValue.trimmingCharacters(in: .whitespaces).isEmpty { code.stringValue = inv }
                field.stringValue = raw
            }
            guard let u = parse(raw) else {
                alert.informativeText = "Esa URL no sirve: tiene que ser https (por ejemplo https://macbook-duo.tu-usuario.workers.dev)."
                continue
            }
            let inv = code.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
            if let problem = checkInvite(server: u, code: inv) {
                alert.informativeText = problem
                continue
            }
            UserDefaults.standard.set(inv, forKey: "invite")
            return u
        }
        return nil
    }

    /// POST /invite: nil si el código sirve o el servidor no pide (o es anterior al código); si no, el motivo.
    /// Síncrono, con tope de 15 s: corre dentro del diálogo modal.
    static func checkInvite(server: URL, code: String) -> String? {
        var req = URLRequest(url: server.appendingPathComponent("invite"), timeoutInterval: 15)
        req.httpMethod = "POST"
        if !code.isEmpty { req.setValue(code, forHTTPHeaderField: "X-Duo-Invite") }
        let done = DispatchSemaphore(value: 0)
        var result: String?
        URLSession.shared.dataTask(with: req) { data, resp, err in
            defer { done.signal() }
            if let err { result = "El servidor no responde: \(err.localizedDescription)"; return }
            switch (resp as? HTTPURLResponse)?.statusCode {
            case 200: break
            case 429: result = "Demasiados intentos: espera un minuto y vuelve a probar."; return
            default: return // servidor anterior al código de invitación
            }
            guard let data, let j = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                  j["required"] as? Bool == true, j["ok"] as? Bool != true else { return }
            result = code.isEmpty ? "Este servidor pide un código de invitación: escríbelo en el segundo campo."
                                  : "El código de invitación no es correcto."
        }.resume()
        done.wait()
        return result
    }
}
