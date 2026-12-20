import AppKit
import DuoCore

/// El tamaño del Dock ligado al "Tamaño de la interfaz del Mac" del teléfono (pantalla virtual).
///
/// En una pantalla virtual con menos puntos el Dock ocupa proporcionalmente más, y un solo tamaño no sirve para
/// Normal y para Grande. Al cambiar de escala se guarda el tamaño que tenía el Dock en la escala anterior (lo que
/// el usuario haya ajustado en Ajustes del Sistema) y, si la nueva ya tiene uno guardado, se aplica. Así basta con
/// ajustarlo una vez en cada escala. Al cerrar la sesión vuelve al tamaño de "Normal".
final class DockSize {
    private let key = "dockSizeByScale"
    private var current: String?

    /// La escala "Normal" del teléfono: su tamaño de Dock es el que queda al desconectar.
    private static let normal = String(format: "%.2f", 0.8)

    /// Llamar cada vez que se aplica la pantalla virtual con la escala de interfaz pedida.
    func scaleApplied(_ uiScale: Double) {
        let new = String(format: "%.2f", uiScale)
        defer { current = new }
        if current == new { return }
        var sizes = saved
        if let old = current, let now = Self.read() { sizes[old] = now } // lo que haya ajustado en la escala anterior
        saved = sizes
        apply(sizes[new], label: new)
    }

    /// Fin de la sesión: se guarda el tamaño de la escala en uso y el Dock vuelve al de "Normal", para usar el
    /// Mac directamente. (Si el host se cierra de golpe no alcanza a volver; queda hasta la próxima sesión.)
    func sessionEnded() {
        defer { current = nil }
        guard let cur = current else { return }
        var sizes = saved
        if let now = Self.read() { sizes[cur] = now }
        saved = sizes
        if cur != Self.normal { apply(sizes[Self.normal], label: "\(Self.normal) (sesión cerrada)") }
    }

    private var saved: [String: Int] {
        get { UserDefaults.standard.dictionary(forKey: key) as? [String: Int] ?? [:] }
        set { UserDefaults.standard.set(newValue, forKey: key) }
    }

    private func apply(_ size: Int?, label: String) {
        guard let size, size != Self.read() else { return }
        Self.write(size)
        duoLog("Dock: tamaño \(size) para la interfaz \(label)")
    }

    private static let dock = "com.apple.dock" as CFString

    private static func read() -> Int? {
        CFPreferencesAppSynchronize(dock)
        return (CFPreferencesCopyAppValue("tilesize" as CFString, dock) as? NSNumber)?.intValue
    }

    private static func write(_ size: Int) {
        CFPreferencesSetAppValue("tilesize" as CFString, NSNumber(value: min(max(size, 16), 128)), dock)
        CFPreferencesAppSynchronize(dock)
        // El Dock solo lee el tamaño al arrancar; launchd lo vuelve a abrir al instante.
        NSRunningApplication.runningApplications(withBundleIdentifier: "com.apple.dock").first?.forceTerminate()
    }
}
