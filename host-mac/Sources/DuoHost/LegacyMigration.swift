import DuoCore
import Foundation

/// Identificadores de la app. Hasta 2026-12 se llamaba "MacBook Duo" (bundle id dev.macbookduo.host); al
/// cambiar a Tinybook, macOS la ve como otra app: otro dominio de `defaults`, otro servicio del Llavero y
/// otros permisos. Lo guardado se migra una vez (aquí y en Store); los permisos se dan de nuevo.
enum AppID {
    static let bundle = "io.github.sshlpe.tinybook"
    static let legacyBundle = "dev.macbookduo.host"
}

enum LegacyMigration {
    /// Copia las preferencias del dominio viejo a las de la app (servidor, tamaños del Dock, ajustes de
    /// desarrollo) si aún no hay nada, y borra el dominio viejo.
    static func migrateDefaults() {
        guard Bundle.main.bundleIdentifier == AppID.bundle else { return } // solo en el .app (no swift run)
        let old = AppID.legacyBundle as CFString
        let user = kCFPreferencesCurrentUser, host = kCFPreferencesAnyHost
        guard let keys = CFPreferencesCopyKeyList(old, user, host) as? [String], !keys.isEmpty,
              let values = CFPreferencesCopyMultiple(keys as CFArray, old, user, host) as? [String: Any] else { return }
        let defaults = UserDefaults.standard
        // loginItemConfigured no se copia: el ítem de inicio de sesión era de la app vieja, y la nueva
        // tiene que registrarse a sí misma.
        var copied: [String] = []
        for (k, v) in values where k != "loginItemConfigured" && defaults.object(forKey: k) == nil {
            defaults.set(v, forKey: k)
            copied.append(k)
        }
        CFPreferencesSetMultiple(nil, keys as CFArray, old, user, host)
        CFPreferencesSynchronize(old, user, host)
        duoLog("migración: preferencias de \(AppID.legacyBundle) copiadas (\(copied.sorted().joined(separator: ", ")))")
    }
}
