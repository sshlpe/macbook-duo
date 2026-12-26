import CoreGraphics
import DuoCore
import Foundation

/// Pantalla de bloqueo del Mac: saber si está puesta, ponerla y escribir ahí la contraseña que manda el teléfono.
/// La contraseña no se guarda ni se registra. Requiere Accesibilidad, igual que el teclado.
enum MacLock {
    /// Está bloqueado y esta sesión es la que se ve. Si se cambió de usuario, no: esa pantalla es de otra persona.
    static var isLocked: Bool {
        guard let d = CGSessionCopyCurrentDictionary() as? [String: Any] else { return false }
        return (d["CGSSessionScreenIsLocked"] as? Bool) == true && (d[kCGSessionOnConsoleKey as String] as? Bool) == true
    }

    private static var unlocking = false

    /// Un solo intento por mensaje. Se comprueba el bloqueo al empezar y otra vez justo antes de escribir: así la
    /// contraseña no termina en otra ventana. `stillOk`: la sesión del teléfono sigue abierta.
    static func unlock(_ password: String, with keys: KeyInjector, stillOk: @escaping () -> Bool) {
        guard !unlocking, !password.isEmpty, password.utf8.count <= 512 else { return }
        guard isLocked else { duoLog("desbloquear: el Mac no está bloqueado"); return }
        unlocking = true
        keys.releaseAll()
        // Mayúsculas sola muestra el campo sin escribir nada.
        keys.handle(.key(Key(code: "ShiftLeft", down: true, mods: [])))
        keys.handle(.key(Key(code: "ShiftLeft", down: false, mods: [])))
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) {
            unlocking = false
            guard stillOk(), isLocked else { duoLog("desbloquear: ya no está bloqueado"); return }
            // Lo que haya quedado en el campo se reemplaza.
            keys.handle(.shortcut(Shortcut(keys: ["meta", "KeyA"])))
            keys.handle(.shortcut(Shortcut(keys: ["Backspace"])))
            keys.handle(.textInsert(TextInsert(text: password, then: .enter)))
        }
    }

    /// Bloquea con ⌃⌘Q y comprueba que haya quedado así.
    static func lock(attempts: Int = 3) {
        guard !isLocked else { return }
        guard attempts > 0 else { duoLog("⚠︎ no se pudo bloquear el Mac"); return }
        KeyInjector().handle(.shortcut(Shortcut(keys: ["ctrl", "meta", "KeyQ"])))
        DispatchQueue.main.asyncAfter(deadline: .now() + 2) {
            if isLocked { duoLog("Mac bloqueado al terminar la sesión") } else { lock(attempts: attempts - 1) }
        }
    }
}
