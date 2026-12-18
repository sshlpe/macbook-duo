import AppKit
import DuoCore

// MacBook Duo · Host. App de barra de menú (LSUIElement en el .app).
// Servidor: DUO_SERVER, o `defaults write dev.macbookduo.host server <url>`, o el Worker de producción.

setvbuf(stdout, nil, _IOLBF, 0)

let defaultServer = "https://macbook-duo.seba98-lepe.workers.dev"
let serverString = ProcessInfo.processInfo.environment["DUO_SERVER"]
    ?? UserDefaults.standard.string(forKey: "server")
    ?? defaultServer
guard let server = URL(string: serverString), server.scheme == "https" || server.host == "127.0.0.1" || server.host == "localhost" else {
    duoLog("servidor inválido: \(serverString) (debe ser https, o localhost para desarrollo)")
    exit(1)
}

/// Una app de barra de menú no tiene ventana: si se abre otra vez (Spotlight, Finder, Launchpad) mientras
/// corre, macOS no muestra nada. Aquí se reacciona a eso.
final class AppDelegate: NSObject, NSApplicationDelegate {
    let controller: HostController
    init(controller: HostController) { self.controller = controller }
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        controller.reopened()
        return false
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.accessory)
let controller = HostController(server: server)
let delegate = AppDelegate(controller: controller)
app.delegate = delegate
controller.start()
signal(SIGINT) { _ in exit(0) }
app.run()
