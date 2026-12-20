import AppKit
import DuoCore
import ScreenCaptureKit
import UniformTypeIdentifiers

// Prueba manual de la pantalla virtual, dentro de un NSApplication (como la app real):
//   .build/release/DuoDisplayProbe ANCHO ALTO [ANCHO2 ALTO2] [--mirror] [--seconds N] [--shot carpeta]
// Con un segundo tamaño, redimensiona la misma pantalla. Con --shot guarda un cuadro de cada tamaño.
let args = CommandLine.arguments
func opt(_ name: String) -> String? { args.firstIndex(of: name).flatMap { $0 + 1 < args.count ? args[$0 + 1] : nil } }
let nums = args.dropFirst().prefix { !$0.hasPrefix("--") }.compactMap { Double($0) }
let sizes = stride(from: 0, to: nums.count - 1, by: 2).map { CGSize(width: nums[$0], height: nums[$0 + 1]) }
let mirror = args.contains("--mirror")
let secs = opt("--seconds").flatMap(Double.init) ?? 2
let shotDir = opt("--shot")

@MainActor
func report(_ id: CGDirectDisplayID, _ tag: String) async {
    let m = CGDisplayCopyDisplayMode(id)
    print("[\(tag)] id \(id) bounds \(CGDisplayBounds(id)) online \(CGDisplayIsOnline(id) != 0) principal \(CGMainDisplayID() == id)",
          "modo \(m.map { "\($0.width)×\($0.height) pt \($0.pixelWidth)×\($0.pixelHeight) px" } ?? "nil")")
    guard let c = try? await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true) else {
        print("[\(tag)] SC: sin permiso"); return
    }
    for d in c.displays { print("[\(tag)] SC \(d.displayID) \(d.width)×\(d.height)\(d.displayID == id ? " ← virtual" : "")") }
    guard let shotDir, let d = c.displays.first(where: { $0.displayID == id }) else { return }
    let cfg = SCStreamConfiguration()
    cfg.width = d.width * 2; cfg.height = d.height * 2
    do {
        let img = try await SCScreenshotManager.captureImage(contentFilter: SCContentFilter(display: d, excludingWindows: []), configuration: cfg)
        let url = URL(fileURLWithPath: shotDir).appendingPathComponent("vd-\(tag).png")
        if let dest = CGImageDestinationCreateWithURL(url as CFURL, UTType.png.identifier as CFString, 1, nil) {
            CGImageDestinationAddImage(dest, img, nil); CGImageDestinationFinalize(dest)
        }
        print("[\(tag)] cuadro \(img.width)×\(img.height) → \(url.path)")
    } catch { print("[\(tag)] captura falló: \(error.localizedDescription)") }
}

final class Probe: NSObject, NSApplicationDelegate {
    let vd = VirtualDisplay()
    func applicationDidFinishLaunching(_ n: Notification) {
        Task { @MainActor in
            print("disponible:", VirtualDisplay.available)
            if let h = opt("--hold-fake").flatMap(Double.init) { await MultiProbe(shotDir: nil).hold(h); return }
            if args.contains("--multi") { await MultiProbe(shotDir: shotDir).run(); return }
            for (i, s) in sizes.enumerated() {
                if i > 0, args.contains("--gap") { vd.destroy(); try? await Task.sleep(for: .seconds(1)) }
                let t0 = Date()
                guard await vd.apply(points: s, mirror: mirror), let id = vd.displayID else { print("falló \(s)"); exit(1) }
                print(String(format: "aplicado %@ en %.0f ms", "\(vd.points)", Date().timeIntervalSince(t0) * 1000))
                try? await Task.sleep(for: .milliseconds(600))
                await report(id, "\(i)")
                try? await Task.sleep(for: .seconds(secs))
            }
            vd.destroy()
            try? await Task.sleep(for: .seconds(1))
            var n: UInt32 = 0; CGGetOnlineDisplayList(0, nil, &n)
            print("fin; pantallas: \(n), principal \(CGMainDisplayID()) \(CGDisplayBounds(CGMainDisplayID()))")
            exit(0)
        }
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.accessory)
let probe = Probe()
app.delegate = probe
app.run()
