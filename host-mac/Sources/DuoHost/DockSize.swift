import AppKit
import DuoCore

/// El tamaño del Dock ligado al "Tamaño de la interfaz del Mac" del teléfono (pantalla virtual).
///
/// En una pantalla virtual con menos puntos el Dock ocupa proporcionalmente más, y un solo tamaño no sirve para
/// Normal y para Grande. Al cambiar de escala se guarda el tamaño que tenía el Dock en la escala anterior (lo que
/// el usuario haya ajustado en Ajustes del Sistema) y, si la nueva ya tiene uno guardado, se aplica. Así basta con
/// ajustarlo una vez en cada escala. No se revierte al desconectar: es un ajuste de macOS que el usuario eligió.
final class DockSize {
    private let key = "dockSizeByScale"
    private var current: String?

    /// Llamar cada vez que se aplica la pantalla virtual con la escala de interfaz pedida.
    func scaleApplied(_ uiScale: Double) {
        let new = String(format: "%.2f", uiScale)
        defer { current = new }
        guard let old = current, old != new else { return }
        var sizes = UserDefaults.standard.dictionary(forKey: key) as? [String: Int] ?? [:]
        if let now = Self.read() { sizes[old] = now }
        UserDefaults.standard.set(sizes, forKey: key)
        guard let want = sizes[new], want != Self.read() else { return }
        Self.write(want)
        duoLog("Dock: tamaño \(want) para la interfaz \(new)")
    }

    /// Una sesión nueva parte sin escala anterior (no se guarda nada hasta el primer cambio).
    func reset() { current = nil }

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
