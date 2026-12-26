import CoreGraphics
import DuoCore
import Foundation

/// Teclado del Mac desde el teléfono (E3). Tres caminos, según protocolo.md §4:
///  - `key`: tecla física por posición (KeyboardEvent.code), para atajos y teclas sin texto (⌘Z, flechas, Esc).
///  - `text.insert`: texto Unicode, independiente del layout del Mac (ñ, tildes, emoji).
///  - `shortcut`: una combinación completa (paleta de comandos, gestos de 3 dedos).
/// Los modificadores se publican como teclas reales (flagsChanged), igual que un teclado físico: así
/// funcionan los atajos de sistema como ⌘⇧5 y el selector de apps con ⌘ mantenido (spike de atajos).
final class KeyInjector {
    private let source = CGEventSource(stateID: .hidSystemState)
    /// Modificadores mantenidos explícitamente por el viewer (tecla de modificador abajo).
    private var held: Set<KeyMods> = []
    /// Modificadores que agregamos para una tecla concreta (mods "sticky"); se sueltan con su tecla.
    private var extrasByCode: [String: [KeyMods]] = [:]
    /// Teclas no modificadoras abajo, para soltarlas si se corta la sesión.
    private var down: Set<String> = []
    /// Red de seguridad: un modificador mantenido sin ninguna otra tecla durante un rato se suelta solo.
    /// Un ⌘ trabado convierte cada Enter en ⌘Enter y cada ⌫ en ⌘⌫; es el peor fallo posible del teclado.
    private var heldWatchdog: DispatchWorkItem?
    private let heldTimeout: TimeInterval = 15

    // MARK: entrada

    func handle(_ msg: InputMessage) {
        switch msg {
        case .key(let k): key(k.code, down: k.down, mods: k.mods)
        case .textInsert(let t): insert(t.text, enter: t.then == .enter)
        case .shortcut(let s): shortcut(s.keys)
        case .releaseAll: releaseAll()
        default: break
        }
    }

    func releaseAll() {
        for code in down { if let kc = Self.codes[code] { post(kc, down: false) } }
        down.removeAll()
        for m in Array(held) + extrasByCode.values.flatMap({ $0 }) { modifier(m, down: false) }
        held.removeAll()
        extrasByCode.removeAll()
    }

    // MARK: teclas

    private func key(_ code: String, down isDown: Bool, mods: [KeyMods]) {
        // Diagnóstico: código y modificadores, nunca el texto.
        duoLog("tecla \(code) \(isDown ? "↓" : "↑") mods=\(mods.map(\.rawValue)) mantenidos=\(held.map(\.rawValue).sorted())")
        armWatchdog()
        if let m = Self.modifierCodes[code] {
            // La tecla de modificador misma (⌘ mantenido para ⌘⇥⇥⇥, ⌘ + clic…).
            if isDown, !held.contains(m) { held.insert(m); modifier(m, down: true) }
            if !isDown, held.contains(m) { held.remove(m); modifier(m, down: false) }
            return
        }
        guard let kc = Self.codes[code] else { duoLog("tecla desconocida: \(code)"); return }
        if isDown {
            let repeating = down.contains(code)
            if !repeating {
                let extras = mods.filter { !held.contains($0) }
                for m in extras { modifier(m, down: true) }
                extrasByCode[code] = extras
                down.insert(code)
            }
            post(kc, down: true, autorepeat: repeating)
        } else {
            guard down.contains(code) else { return }
            post(kc, down: false)
            down.remove(code)
            for m in (extrasByCode.removeValue(forKey: code) ?? []).reversed() { modifier(m, down: false) }
        }
    }

    private func shortcut(_ keys: [String]) {
        guard let last = keys.last else { return }
        let mods = keys.dropLast().compactMap { KeyMods(rawValue: $0) }
        duoLog("atajo \(keys.joined(separator: "+"))")
        key(last, down: true, mods: Array(mods))
        key(last, down: false, mods: Array(mods))
    }

    // MARK: texto Unicode

    private func armWatchdog() {
        heldWatchdog?.cancel()
        guard !held.isEmpty else { return }
        let w = DispatchWorkItem { [weak self] in
            guard let self, !self.held.isEmpty else { return }
            duoLog("modificadores mantenidos sin actividad (\(self.held.map(\.rawValue))): se sueltan")
            for m in self.held { self.modifier(m, down: false) }
            self.held.removeAll()
        }
        heldWatchdog = w
        DispatchQueue.main.asyncAfter(deadline: .now() + heldTimeout, execute: w)
    }

    private func insert(_ text: String, enter: Bool) {
        // Sin el largo: puede ser la contraseña del Mac.
        duoLog("texto\(enter ? " + Enter" : "")")
        // Saltos de línea y tabulaciones van como teclas (Return/Tab), no como texto.
        var chunk: [UniChar] = []
        func flush() {
            var i = 0
            while i < chunk.count {
                // CGEventKeyboardSetUnicodeString admite ~20 unidades UTF-16 por evento.
                var end = min(i + 20, chunk.count)
                if end < chunk.count, UTF16.isLeadSurrogate(chunk[end - 1]) { end -= 1 }
                let part = Array(chunk[i..<end])
                for isDown in [true, false] {
                    guard let ev = CGEvent(keyboardEventSource: source, virtualKey: 0, keyDown: isDown) else { continue }
                    ev.flags = []
                    part.withUnsafeBufferPointer { ev.keyboardSetUnicodeString(stringLength: part.count, unicodeString: $0.baseAddress) }
                    ev.post(tap: .cghidEventTap)
                }
                i = end
            }
            chunk.removeAll()
        }
        for ch in text {
            if ch == "\n" || ch == "\r\n" || ch == "\r" { flush(); tap(0x24) }
            else if ch == "\t" { flush(); tap(0x30) }
            else { chunk.append(contentsOf: String(ch).utf16) }
        }
        flush()
        if enter { tap(0x24) }
    }

    // MARK: publicación

    private func tap(_ kc: CGKeyCode) { post(kc, down: true); post(kc, down: false) }

    private var flags: CGEventFlags {
        var f: CGEventFlags = []
        for m in held.union(extrasByCode.values.flatMap { $0 }) { f.insert(Self.flag(m)) }
        return f
    }

    private func post(_ kc: CGKeyCode, down isDown: Bool, autorepeat: Bool = false) {
        guard let ev = CGEvent(keyboardEventSource: source, virtualKey: kc, keyDown: isDown) else { return }
        var f = flags
        // Flechas, F-keys y teclas de navegación llevan estas marcas en un teclado real; algunas apps las miran.
        if Self.navigation.contains(kc) { f.insert(.maskSecondaryFn); f.insert(.maskNumericPad) }
        ev.flags = f
        if autorepeat { ev.setIntegerValueField(.keyboardEventAutorepeat, value: 1) }
        ev.post(tap: .cghidEventTap)
    }

    private func modifier(_ m: KeyMods, down isDown: Bool) {
        guard let ev = CGEvent(keyboardEventSource: source, virtualKey: Self.modifierKey(m), keyDown: isDown) else { return }
        ev.type = .flagsChanged
        var f = flags
        if isDown { f.insert(Self.flag(m)) } else { f.remove(Self.flag(m)) }
        ev.flags = f
        ev.post(tap: .cghidEventTap)
    }

    // MARK: tablas

    private static func flag(_ m: KeyMods) -> CGEventFlags {
        switch m {
        case .meta: return .maskCommand
        case .shift: return .maskShift
        case .alt: return .maskAlternate
        case .ctrl: return .maskControl
        case .fn: return .maskSecondaryFn
        }
    }

    private static func modifierKey(_ m: KeyMods) -> CGKeyCode {
        switch m {
        case .meta: return 0x37
        case .shift: return 0x38
        case .alt: return 0x3A
        case .ctrl: return 0x3B
        case .fn: return 0x3F
        }
    }

    private static let modifierCodes: [String: KeyMods] = [
        "MetaLeft": .meta, "MetaRight": .meta, "ShiftLeft": .shift, "ShiftRight": .shift,
        "AltLeft": .alt, "AltRight": .alt, "ControlLeft": .ctrl, "ControlRight": .ctrl, "Fn": .fn,
    ]

    private static let navigation: Set<CGKeyCode> = [0x7B, 0x7C, 0x7D, 0x7E, 0x73, 0x77, 0x74, 0x79, 0x75]

    /// KeyboardEvent.code (posición física) → código virtual de macOS (kVK_*).
    static let codes: [String: CGKeyCode] = {
        var t: [String: CGKeyCode] = [
            "KeyA": 0x00, "KeyS": 0x01, "KeyD": 0x02, "KeyF": 0x03, "KeyH": 0x04, "KeyG": 0x05, "KeyZ": 0x06,
            "KeyX": 0x07, "KeyC": 0x08, "KeyV": 0x09, "KeyB": 0x0B, "KeyQ": 0x0C, "KeyW": 0x0D, "KeyE": 0x0E,
            "KeyR": 0x0F, "KeyY": 0x10, "KeyT": 0x11, "KeyO": 0x1F, "KeyU": 0x20, "KeyI": 0x22, "KeyP": 0x23,
            "KeyL": 0x25, "KeyJ": 0x26, "KeyK": 0x28, "KeyN": 0x2D, "KeyM": 0x2E,
            "Digit1": 0x12, "Digit2": 0x13, "Digit3": 0x14, "Digit4": 0x15, "Digit6": 0x16, "Digit5": 0x17,
            "Equal": 0x18, "Digit9": 0x19, "Digit7": 0x1A, "Minus": 0x1B, "Digit8": 0x1C, "Digit0": 0x1D,
            "BracketRight": 0x1E, "BracketLeft": 0x21, "Quote": 0x27, "Semicolon": 0x29, "Backslash": 0x2A,
            "Comma": 0x2B, "Slash": 0x2C, "Period": 0x2F, "Backquote": 0x32, "IntlBackslash": 0x0A,
            "Enter": 0x24, "NumpadEnter": 0x4C, "Tab": 0x30, "Space": 0x31, "Backspace": 0x33, "Escape": 0x35,
            "CapsLock": 0x39, "Delete": 0x75, "Home": 0x73, "End": 0x77, "PageUp": 0x74, "PageDown": 0x79,
            "ArrowLeft": 0x7B, "ArrowRight": 0x7C, "ArrowDown": 0x7D, "ArrowUp": 0x7E,
        ]
        let f: [CGKeyCode] = [0x7A, 0x78, 0x63, 0x76, 0x60, 0x61, 0x62, 0x64, 0x65, 0x6D, 0x67, 0x6F]
        for (i, kc) in f.enumerated() { t["F\(i + 1)"] = kc }
        return t
    }()
}
