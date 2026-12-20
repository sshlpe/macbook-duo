import AppKit
import DuoCore

// Tinybook · Host. App de barra de menú (LSUIElement en el .app).
// Servidor (tu Worker de Cloudflare): DUO_SERVER, o `defaults write io.github.sshlpe.tinybook server <url>`; si no hay
// ninguno, se pide al primer arranque y se guarda. No hay servidor por defecto: cada quien despliega el suyo.

setvbuf(stdout, nil, _IOLBF, 0)
UpdaterSelfTest.runIfRequested()

let app = NSApplication.shared
app.setActivationPolicy(.accessory)

LegacyMigration.migrateDefaults()

// DUO_SERVER no se guarda: es para correr contra el Worker local sin tocar la configuración.
let configured = ProcessInfo.processInfo.environment["DUO_SERVER"].flatMap(ServerSetting.parse)
    ?? UserDefaults.standard.string(forKey: "server").flatMap(ServerSetting.parse)
guard let server = configured ?? ServerSetting.ask() else {
    duoLog("sin servidor configurado: se cierra")
    exit(1)
}
if configured == nil { UserDefaults.standard.set(server.absoluteString, forKey: "server") }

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

let controller = HostController(server: server)
let delegate = AppDelegate(controller: controller)
app.delegate = delegate
controller.start()
signal(SIGINT) { _ in exit(0) }
app.run()
