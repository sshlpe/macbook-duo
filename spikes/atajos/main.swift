// Spike 2 (Fase 2): ¿macOS dispara los atajos de sistema cuando los publicamos con CGEvent?
//
//   atajos check                              estado del permiso para publicar eventos
//   atajos send cmd+shift+5 [opciones]        publica un atajo
//   atajos suite [--tap hid|session] [--include-lock]   batería interactiva → resultados-<tap>.md
//
// Opciones de send: --delay <s> (def. 3)  --tap hid|session (def. hid)
//                   --hold <ms> (mantener modificadores, p. ej. ⌘⇥)  --repeat <n> (pulsar la tecla n veces)

import ApplicationServices
import Foundation

// MARK: - Teclas (códigos virtuales ANSI de Carbon, kVK_*)

let keyCodes: [String: CGKeyCode] = [
    "a": 0x00, "s": 0x01, "d": 0x02, "f": 0x03, "h": 0x04, "g": 0x05, "z": 0x06, "x": 0x07,
    "c": 0x08, "v": 0x09, "b": 0x0B, "q": 0x0C, "w": 0x0D, "e": 0x0E, "r": 0x0F, "y": 0x10,
    "t": 0x11, "1": 0x12, "2": 0x13, "3": 0x14, "4": 0x15, "6": 0x16, "5": 0x17, "9": 0x19,
    "7": 0x1A, "8": 0x1C, "0": 0x1D, "o": 0x1F, "u": 0x20, "i": 0x22, "p": 0x23, "l": 0x25,
    "j": 0x26, "k": 0x28, "n": 0x2D, "m": 0x2E,
    "return": 0x24, "enter": 0x24, "tab": 0x30, "space": 0x31, "delete": 0x33, "esc": 0x35,
    "left": 0x7B, "right": 0x7C, "down": 0x7D, "up": 0x7E,
    "f1": 0x7A, "f2": 0x78, "f3": 0x63, "f4": 0x76, "f5": 0x60, "f6": 0x61,
    "f7": 0x62, "f8": 0x64, "f9": 0x65, "f10": 0x6D, "f11": 0x67, "f12": 0x6F,
]

struct Modifier {
    let keyCode: CGKeyCode
    let flag: CGEventFlags
}

let modifiers: [String: Modifier] = [
    "cmd": Modifier(keyCode: 0x37, flag: .maskCommand),
    "shift": Modifier(keyCode: 0x38, flag: .maskShift),
    "opt": Modifier(keyCode: 0x3A, flag: .maskAlternate),
    "ctrl": Modifier(keyCode: 0x3B, flag: .maskControl),
    "fn": Modifier(keyCode: 0x3F, flag: .maskSecondaryFn),
]
let modifierAliases = ["command": "cmd", "⌘": "cmd", "⇧": "shift", "option": "opt", "alt": "opt", "⌥": "opt",
                       "control": "ctrl", "⌃": "ctrl"]

struct Combo: CustomStringConvertible {
    let mods: [Modifier]
    let key: CGKeyCode
    let text: String
    var description: String { text }

    init(_ text: String) throws {
        let parts = text.lowercased().split(separator: "+").map(String.init)
        guard let last = parts.last, let key = keyCodes[last] else {
            throw CLIError("tecla desconocida en «\(text)». Teclas: \(keyCodes.keys.sorted().joined(separator: " "))")
        }
        self.mods = try parts.dropLast().map { raw in
            let name = modifierAliases[raw] ?? raw
            guard let m = modifiers[name] else { throw CLIError("modificador desconocido «\(raw)» (cmd shift opt ctrl fn)") }
            return m
        }
        self.key = key
        self.text = text
    }
}

struct CLIError: Error, CustomStringConvertible {
    let description: String
    init(_ d: String) { description = d }
}

// MARK: - Publicación de eventos

enum Tap: String {
    case hid, session
    var location: CGEventTapLocation { self == .hid ? .cghidEventTap : .cgSessionEventTap }
}

/// Simula un teclado físico: cada modificador baja con un flagsChanged acumulativo, la tecla se pulsa
/// con los flags activos y luego los modificadores suben en orden inverso. Algunos atajos (⌘⇥)
/// necesitan ver los modificadores realmente presionados, no solo los flags de la tecla.
func post(_ combo: Combo, tap: Tap, holdMs: Int = 0, repeatCount: Int = 1) {
    let source = CGEventSource(stateID: .hidSystemState)
    var flags: CGEventFlags = []

    func send(_ code: CGKeyCode, down: Bool, type: CGEventType? = nil) {
        guard let ev = CGEvent(keyboardEventSource: source, virtualKey: code, keyDown: down) else { return }
        if let type { ev.type = type }
        ev.flags = flags
        ev.post(tap: tap.location)
        usleep(12_000)
    }

    for m in combo.mods {
        flags.insert(m.flag)
        send(m.keyCode, down: true, type: .flagsChanged)
    }
    for i in 0..<max(1, repeatCount) {
        send(combo.key, down: true)
        send(combo.key, down: false)
        if i < repeatCount - 1 { usleep(250_000) }
    }
    if holdMs > 0 { usleep(useconds_t(holdMs) * 1000) }
    for m in combo.mods.reversed() {
        flags.remove(m.flag)
        send(m.keyCode, down: false, type: .flagsChanged)
    }
}

func countdown(_ seconds: Int, _ label: String) {
    guard seconds > 0 else { return }
    for s in stride(from: seconds, to: 0, by: -1) {
        print("\r  \(label) en \(s)… ", terminator: "")
        fflush(stdout)
        sleep(1)
    }
    print("\r  \(label): enviado.        ")
}

func ensureAccess() -> Bool {
    if CGPreflightPostEventAccess() { return true }
    _ = CGRequestPostEventAccess()
    print("""
    ✗ Falta el permiso de Accesibilidad para publicar eventos.
      Ajustes del Sistema → Privacidad y seguridad → Accesibilidad → activa la app de terminal
      desde la que ejecutas esto (Terminal, iTerm, Ghostty, VS Code…). Luego reinicia esa app.
    """)
    return false
}

// MARK: - Batería interactiva

struct Test {
    let combo: String
    let expect: String
    var hold = 0
    var cleanup: String? = nil
    var note: String? = nil
}

let suiteTests: [Test] = [
    Test(combo: "cmd+shift+5", expect: "aparece la barra de captura de pantalla", cleanup: "esc"),
    Test(combo: "cmd+shift+4", expect: "el cursor cambia a la mira de selección", cleanup: "esc"),
    Test(combo: "cmd+shift+3", expect: "se guarda una captura de pantalla completa", note: "crea un archivo en tu carpeta de capturas"),
    Test(combo: "cmd+space", expect: "se abre Spotlight", cleanup: "esc"),
    Test(combo: "cmd+tab", expect: "aparece el selector de apps mientras ⌘ está presionado", hold: 1200, cleanup: "cmd+tab"),
    Test(combo: "ctrl+up", expect: "se abre Mission Control", cleanup: "esc"),
    Test(combo: "ctrl+down", expect: "se abre Exposé de la app", cleanup: "esc"),
    Test(combo: "ctrl+right", expect: "cambia al escritorio de la derecha (necesitas 2+ escritorios)", cleanup: "ctrl+left"),
    Test(combo: "f11", expect: "se muestra el escritorio", cleanup: "f11"),
    Test(combo: "opt+cmd+esc", expect: "aparece la ventana «Forzar salida»", cleanup: "esc"),
]
let lockTest = Test(combo: "ctrl+cmd+q", expect: "se bloquea la pantalla", note: "tendrás que desbloquear el Mac para responder")

func runSuite(tap: Tap, includeLock: Bool) throws {
    var tests = suiteTests
    if includeLock { tests.append(lockTest) }
    let os = ProcessInfo.processInfo.operatingSystemVersionString
    print("""

    Batería de atajos · tap \(tap.rawValue) · macOS \(os)
    Para cada prueba: 3 s de cuenta atrás (deja esta terminal al frente), se envía el atajo,
    se deshace solo cuando corresponde y respondes s (funcionó) / n (no) / o (omitir).

    """)
    var rows: [String] = []
    for (i, t) in tests.enumerated() {
        let combo = try Combo(t.combo)
        print("[\(i + 1)/\(tests.count)] \(t.combo) → esperado: \(t.expect)")
        if let note = t.note { print("  nota: \(note)") }
        print("  Enter para empezar, o «o» para omitir: ", terminator: "")
        if readLine()?.lowercased() == "o" { rows.append("| `\(t.combo)` | \(t.expect) | omitido | |"); continue }
        countdown(3, t.combo)
        post(combo, tap: tap, holdMs: t.hold)
        sleep(2)
        if let c = t.cleanup { post(try Combo(c), tap: tap); usleep(500_000) }
        print("  ¿Funcionó? [s/n/o] ", terminator: "")
        let answer = (readLine() ?? "").lowercased()
        let result = answer.hasPrefix("s") ? "✅ sí" : answer.hasPrefix("n") ? "❌ no" : "omitido"
        print("  ¿Comentario? (Enter para ninguno): ", terminator: "")
        let comment = readLine() ?? ""
        rows.append("| `\(t.combo)` | \(t.expect) | \(result) | \(comment) |")
        print("")
    }
    let md = """
    # Resultados spike 2 · tap `\(tap.rawValue)`

    - macOS: \(os)
    - Fecha: \(ISO8601DateFormatter().string(from: Date()))

    | Atajo | Esperado | Resultado | Comentario |
    |---|---|---|---|
    \(rows.joined(separator: "\n"))

    """
    let path = "resultados-\(tap.rawValue).md"
    try md.write(toFile: path, atomically: true, encoding: .utf8)
    print("Resultados guardados en \(path)")
}

// MARK: - CLI

func option(_ args: [String], _ name: String) -> String? {
    guard let i = args.firstIndex(of: name), i + 1 < args.count else { return nil }
    return args[i + 1]
}

func usage() {
    print("""
    uso:
      atajos check
      atajos send <combo> [--delay 3] [--tap hid|session] [--hold ms] [--repeat n]
      atajos suite [--tap hid|session] [--include-lock]
    ejemplos:
      atajos send cmd+shift+5
      atajos send cmd+tab --hold 1500 --repeat 2
    """)
}

do {
    let args = Array(CommandLine.arguments.dropFirst())
    guard let cmd = args.first else { usage(); exit(1) }
    let tap = Tap(rawValue: option(args, "--tap") ?? "hid") ?? .hid
    switch cmd {
    case "check":
        print(CGPreflightPostEventAccess() ? "✓ Permiso para publicar eventos: concedido" : "✗ Permiso para publicar eventos: NO concedido")
        if !CGPreflightPostEventAccess() { _ = ensureAccess(); exit(1) }
    case "send":
        guard args.count >= 2 else { usage(); exit(1) }
        let combo = try Combo(args[1])
        guard ensureAccess() else { exit(1) }
        countdown(Int(option(args, "--delay") ?? "3") ?? 3, combo.text)
        post(combo, tap: tap, holdMs: Int(option(args, "--hold") ?? "0") ?? 0,
             repeatCount: Int(option(args, "--repeat") ?? "1") ?? 1)
    case "suite":
        guard ensureAccess() else { exit(1) }
        try runSuite(tap: tap, includeLock: args.contains("--include-lock"))
    default:
        usage(); exit(1)
    }
} catch {
    print("error: \(error)")
    exit(1)
}
