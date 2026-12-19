import Foundation
import DuoCore

/// Opciones de línea de comandos. Mismos nombres que los parámetros de `/mac` del spike en navegador,
/// para poder comparar corridas.
struct Config {
    enum Load: String { case scroll, type, off }

    /// El Worker del spike (spikes/latencia: `npx wrangler deploy`). También: DUO_LAT_SERVER.
    var server = URL(string: ProcessInfo.processInfo.environment["DUO_LAT_SERVER"] ?? "https://duo-lat.example.workers.dev")!
    var code = Config.randomCode()
    var load = Load.type
    var mbps = 10.0
    var fps = 60
    /// Divide la resolución de captura (2 = mitad de ancho y alto).
    var scale = 1.0
    /// Nivel H.264 que se fuerza en la respuesta de Safari (hex de 2 dígitos); "off" para no tocarlo.
    var level = "34"
    var pattern = true

    static let alphabet = Array("ABCDEFGHJKLMNPQRSTUVWXYZ23456789")

    static func randomCode() -> String {
        var rng = SystemRandomNumberGenerator()
        return String((0..<6).map { _ in alphabet[Int(rng.next() % UInt64(alphabet.count))] })
    }

    static func parse(_ args: [String] = Array(CommandLine.arguments.dropFirst())) -> Config {
        var c = Config()
        var it = args.makeIterator()
        while let a = it.next() {
            func value() -> String {
                guard let v = it.next() else { fail("falta el valor de \(a)") }
                return v
            }
            switch a {
            case "--server": c.server = URL(string: value()) ?? c.server
            case "--code": c.code = value().uppercased()
            case "--load": c.load = Load(rawValue: value()) ?? { fail("--load: scroll | type | off") }()
            case "--mbps": c.mbps = Double(value()) ?? c.mbps
            case "--fps": c.fps = Int(value()) ?? c.fps
            case "--scale": c.scale = max(1, Double(value()) ?? 1)
            case "--level": c.level = value()
            case "--no-pattern": c.pattern = false
            case "-h", "--help":
                print("""
                Uso: DuoHost [--load scroll|type|off] [--mbps 10] [--fps 60] [--scale 1]
                             [--level 34|off] [--code ABC234] [--no-pattern] [--server URL]

                Comparte la pantalla principal con el receptor del spike de latencia.
                En el Duo abre \(c.server.absoluteString) y escribe el código que aparece.
                Esc en la ventana de prueba, o Ctrl-C en la terminal, para salir.
                """)
                exit(0)
            default: fail("opción desconocida: \(a) (usa --help)")
            }
        }
        if c.code.count != 6 || !c.code.allSatisfy({ alphabet.contains($0) }) {
            fail("el código debe tener 6 caracteres de \(String(alphabet))")
        }
        return c
    }
}

func fail(_ msg: String) -> Never {
    FileHandle.standardError.write(Data("error: \(msg)\n".utf8))
    exit(1)
}

func log(_ msg: String) { duoLog(msg) }
