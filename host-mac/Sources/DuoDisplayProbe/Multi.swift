import AppKit
import CGVirtualDisplayBridge
import DuoCore
import ScreenCaptureKit
import UniformTypeIdentifiers

// Prueba de multipantalla sin un segundo monitor:
//   .build/release/DuoDisplayProbe --multi [--shot carpeta]
// Crea un "monitor falso" (otra CGVirtualDisplay, con otro vendor para que cuente como real) a la derecha de
// la pantalla integrada, pone una ventana de prueba en cada pantalla y mide qué pasa cuando la virtual de
// Tinybook es espejada solo por la integrada (caso A) o solo por el monitor falso (caso B): qué pantallas
// siguen extendidas, cuál es la principal, dónde quedan las ventanas y qué pantallas puede capturar
// ScreenCaptureKit (para las miniaturas del selector).

@MainActor
final class MultiProbe {
    let tinybook = VirtualDisplay()
    var fake: CGVirtualDisplay?
    var windows: [NSWindow] = []
    let shotDir: String?

    init(shotDir: String?) { self.shotDir = shotDir }

    func name(_ id: CGDirectDisplayID) -> String {
        if id == tinybook.displayID || CGDisplayVendorNumber(id) == 0x4455 { return "Tinybook" }
        if let f = fake, id == f.displayID { return "MonitorFalso" }
        if CGDisplayIsBuiltin(id) != 0 { return "Integrada" }
        return "Otra(\(id))"
    }

    func onlineIDs() -> [CGDirectDisplayID] {
        var ids = [CGDirectDisplayID](repeating: 0, count: 16); var n: UInt32 = 0
        CGGetOnlineDisplayList(16, &ids, &n)
        return Array(ids.prefix(Int(n)))
    }

    /// Crea el monitor falso extendido a la derecha de la integrada (1920×1080 a 1×).
    func makeFake() async -> CGDirectDisplayID? {
        let d = CGVirtualDisplayDescriptor()
        d.name = "Monitor falso"
        d.maxPixelsWide = 1920; d.maxPixelsHigh = 1080
        d.sizeInMillimeters = CGSize(width: 600, height: 340)
        d.vendorID = 0x1E6D; d.productID = 0x7777; d.serialNum = 42
        d.queue = DispatchQueue.main
        guard let vd = CGVirtualDisplay(descriptor: d) else { return nil }
        let s = CGVirtualDisplaySettings()
        s.hiDPI = 0
        s.modes = [CGVirtualDisplayMode(width: 1920, height: 1080, refreshRate: 60)]
        guard vd.apply(s) else { return nil }
        fake = vd
        let id = CGDirectDisplayID(vd.displayID)
        for _ in 0..<60 where CGDisplayIsOnline(id) == 0 { try? await Task.sleep(for: .milliseconds(50)) }
        try? await Task.sleep(for: .milliseconds(500))
        let builtin = onlineIDs().first { CGDisplayIsBuiltin($0) != 0 } ?? CGMainDisplayID()
        var cfg: CGDisplayConfigRef?
        CGBeginDisplayConfiguration(&cfg)
        CGConfigureDisplayOrigin(cfg, id, Int32(CGDisplayBounds(builtin).maxX), 0)
        let err = CGCompleteDisplayConfiguration(cfg, .forAppOnly)
        print("monitor falso \(id): online \(CGDisplayIsOnline(id) != 0), disposición \(err == .success ? "ok" : "error \(err.rawValue)")")
        return id
    }

    /// Una ventana de prueba centrada en cada pantalla (la de NSScreen con ese displayID).
    func placeWindows() {
        for screen in NSScreen.screens {
            guard let n = screen.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber else { continue }
            let id = CGDirectDisplayID(n.uint32Value)
            let f = screen.frame
            let w = NSWindow(contentRect: NSRect(x: f.midX - 200, y: f.midY - 120, width: 400, height: 240),
                             styleMask: [.titled], backing: .buffered, defer: false)
            w.title = "Prueba Tinybook: \(name(id))"
            w.isReleasedWhenClosed = false
            let label = NSTextField(labelWithString: "Ventana de prueba creada en \(name(id))")
            label.frame = NSRect(x: 20, y: 100, width: 360, height: 30)
            w.contentView?.addSubview(label)
            w.orderFrontRegardless()
            // Al crearla AppKit la deja en la pantalla principal: se mueve después.
            w.setFrame(NSRect(x: f.midX - 200, y: f.midY - 140, width: 400, height: 280), display: true)
            windows.append(w)
        }
    }

    /// La pantalla bajo el centro de r. Un monitor que espeja comparte coordenadas con la pantalla que espeja:
    /// se prefiere la activa (la que de verdad tiene las ventanas).
    func displayID(at r: CGRect) -> CGDirectDisplayID? {
        var ids = [CGDirectDisplayID](repeating: 0, count: 8); var n: UInt32 = 0
        CGGetDisplaysWithPoint(CGPoint(x: r.midX, y: r.midY), 8, &ids, &n)
        let found = ids.prefix(Int(n))
        return found.first { CGDisplayIsActive($0) != 0 && CGDisplayMirrorsDisplay($0) == kCGNullDirectDisplay } ?? found.first
    }

    func displayAt(_ r: CGRect) -> String { displayID(at: r).map(name) ?? "ninguna" }

    func report(_ tag: String) async {
        print("\n=== \(tag) ===")
        print("principal: \(name(CGMainDisplayID()))")
        for id in onlineIDs() {
            let m = CGDisplayCopyDisplayMode(id)
            let mirrorOf = CGDisplayMirrorsDisplay(id)
            print("  \(name(id)) [\(id)] bounds \(CGDisplayBounds(id)) activa \(CGDisplayIsActive(id) != 0)",
                  "modo \(m.map { "\($0.width)×\($0.height)" } ?? "nil")",
                  mirrorOf != kCGNullDirectDisplay ? "→ espeja \(name(mirrorOf))" : "")
        }
        print("NSScreen: \(NSScreen.screens.compactMap { ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber).map { name(CGDirectDisplayID($0.uint32Value)) } })")
        // Ventanas de prueba y, del resto, solo cuántas hay en cada pantalla.
        let info = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
        let me = ProcessInfo.processInfo.processIdentifier
        var others: [String: Int] = [:]
        for w in info where (w[kCGWindowLayer as String] as? Int) == 0 {
            guard let bd = w[kCGWindowBounds as String] as? NSDictionary, let r = CGRect(dictionaryRepresentation: bd) else { continue }
            if (w[kCGWindowOwnerPID as String] as? Int32) == me { continue }
            others[displayAt(r), default: 0] += 1
        }
        for w in windows {
            let cg = CGRect(x: w.frame.minX, y: NSScreen.screens[0].frame.maxY - w.frame.maxY, width: w.frame.width, height: w.frame.height)
            print("  ventana \"\(w.title)\" → \(displayAt(cg)) (visible \(w.isOnActiveSpace))")
        }
        print("  otras ventanas por pantalla: \(others.sorted { $0.key < $1.key }.map { "\($0.key) \($0.value)" }.joined(separator: ", "))")
        await shots(tag)
    }

    /// Lo que ScreenCaptureKit ofrece capturar, y una miniatura de 320 px de cada pantalla.
    func shots(_ tag: String) async {
        guard let c = try? await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true) else {
            print("  SC: sin permiso de grabación de pantalla"); return
        }
        print("  SC ofrece: \(c.displays.map { "\(name($0.displayID)) \($0.width)×\($0.height)" })")
        for d in c.displays {
            let cfg = SCStreamConfiguration()
            cfg.width = 320; cfg.height = max(1, 320 * d.height / max(d.width, 1))
            let t0 = Date()
            do {
                let img = try await SCScreenshotManager.captureImage(contentFilter: SCContentFilter(display: d, excludingWindows: []), configuration: cfg)
                var where_ = ""
                if let shotDir {
                    let url = URL(fileURLWithPath: shotDir).appendingPathComponent("\(tag)-\(name(d.displayID)).png")
                    if let dest = CGImageDestinationCreateWithURL(url as CFURL, UTType.png.identifier as CFString, 1, nil) {
                        CGImageDestinationAddImage(dest, img, nil); CGImageDestinationFinalize(dest); where_ = " → \(url.lastPathComponent)"
                    }
                }
                print(String(format: "  miniatura %@ %d×%d en %.0f ms%@", name(d.displayID), img.width, img.height, Date().timeIntervalSince(t0) * 1000, where_))
            } catch { print("  miniatura \(name(d.displayID)) falló: \(error.localizedDescription)") }
        }
    }

    func runCase(_ tag: String, mirroredBy target: CGDirectDisplayID, asMain: Bool = false) async {
        let t0 = Date()
        let ok = await tinybook.apply(points: CGSize(width: 1200, height: 780), mirrorOnly: [target])
        print(String(format: "\n%@: virtual espejada solo por %@: %@ en %.0f ms", tag, name(target), ok ? "ok" : "FALLÓ", Date().timeIntervalSince(t0) * 1000))
        if asMain, let id = tinybook.displayID {
            // La principal es la que está en (0, 0): mover la virtual ahí la vuelve principal.
            var cfg: CGDisplayConfigRef?
            CGBeginDisplayConfiguration(&cfg)
            // La principal actual se corre a la izquierda de la virtual, en la misma configuración.
            let oldMain = CGMainDisplayID()
            CGConfigureDisplayOrigin(cfg, id, 0, 0)
            CGConfigureDisplayOrigin(cfg, oldMain, -Int32(CGDisplayBounds(oldMain).width), 0)
            let e = CGCompleteDisplayConfiguration(cfg, .forAppOnly)
            print("  virtual como principal: \(e == .success ? "ok" : "error \(e.rawValue)")")
        }
        try? await Task.sleep(for: .milliseconds(1500))
        await report("\(tag) con Tinybook")
        tinybook.destroy()
        try? await Task.sleep(for: .milliseconds(1500))
        await report("\(tag) después de quitar Tinybook")
    }

    /// `--hold-fake N`: deja el monitor falso con una ventana de prueba durante N segundos (para
    /// bench/multi.mjs) y escribe una línea "ventana: …" cada vez que la ventana cambia de pantalla, de lugar
    /// o de visibilidad. Desde el host es la ventana de otra app.
    func hold(_ secs: Double) async {
        guard let fakeID = await makeFake() else { print("no se pudo crear el monitor falso"); exit(1) }
        try? await Task.sleep(for: .milliseconds(1000))
        placeWindows()
        print("monitor falso listo: id \(fakeID)")
        let end = Date().addingTimeInterval(secs)
        var last = ""
        while Date() < end {
            let me = ProcessInfo.processInfo.processIdentifier
            let info = CGWindowListCopyWindowInfo([.optionAll], kCGNullWindowID) as? [[String: Any]] ?? []
            var lines: [String] = []
            for w in windows {
                let num = CGWindowID(w.windowNumber)
                guard let i = info.first(where: { ($0[kCGWindowNumber as String] as? CGWindowID) == num && ($0[kCGWindowOwnerPID as String] as? Int32) == me }),
                      let bd = i[kCGWindowBounds as String] as? NSDictionary, let r = CGRect(dictionaryRepresentation: bd) else { continue }
                let onScreen = (i[kCGWindowIsOnscreen as String] as? Bool) ?? false
                // Posición relativa al origen de la pantalla: la disposición se corre cuando la virtual cambia de ancho.
                let o = displayID(at: r).map { CGDisplayBounds($0).origin } ?? .zero
                lines.append("\(w.title.replacingOccurrences(of: "Prueba Tinybook: ", with: "")) → \(displayAt(r)) +\(Int(r.minX - o.x)),\(Int(r.minY - o.y)) \(Int(r.width))×\(Int(r.height))\(onScreen ? "" : " OCULTA")")
            }
            let line = "ventana: " + lines.joined(separator: " | ")
            if line != last { print(line); fflush(stdout); last = line }
            try? await Task.sleep(for: .milliseconds(300))
        }
        for w in windows { w.close() }
        fake = nil
        exit(0)
    }

    func run() async {
        await report("inicio")
        guard let fakeID = await makeFake() else { print("no se pudo crear el monitor falso"); exit(1) }
        try? await Task.sleep(for: .milliseconds(1000))
        placeWindows()
        try? await Task.sleep(for: .milliseconds(500))
        await report("con monitor falso")
        let builtin = onlineIDs().first { CGDisplayIsBuiltin($0) != 0 } ?? CGMainDisplayID()
        if !args.contains("--only-c"), !args.contains("--only-d"), !args.contains("--only-e") { await runCase("caso A", mirroredBy: builtin) }
        if !args.contains("--only-c"), !args.contains("--only-d"), !args.contains("--only-e") { await runCase("caso B", mirroredBy: fakeID) }
        if !args.contains("--only-d"), !args.contains("--only-e") { await runCase("caso C", mirroredBy: fakeID, asMain: true) }
        if args.contains("--only-e") {
            // Caso E: virtual extendida, se mueve la ventana del monitor falso a ella y recién entonces el
            // monitor falso pasa a espejarla. Al terminar, al revés: se deshace el espejo, la ventana vuelve y
            // se quita la virtual.
            let fakeOrigin = CGDisplayBounds(fakeID).origin
            guard await tinybook.apply(points: CGSize(width: 1200, height: 780), mirror: false), let vid = tinybook.displayID else { print("E: falló"); exit(1) }
            try? await Task.sleep(for: .milliseconds(1000))
            await report("caso E, virtual extendida")
            let w = windows.first { $0.title.hasSuffix("MonitorFalso") }!
            let saved = w.frame
            let vs = NSScreen.screens.first { ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == vid }!
            w.setFrame(NSRect(x: vs.frame.midX - 200, y: vs.frame.midY - 140, width: 400, height: 280), display: true)
            try? await Task.sleep(for: .milliseconds(500))
            await report("caso E, ventana movida a la virtual")
            var cfg: CGDisplayConfigRef?
            CGBeginDisplayConfiguration(&cfg)
            CGConfigureDisplayMirrorOfDisplay(cfg, fakeID, vid)
            var e = CGCompleteDisplayConfiguration(cfg, .forAppOnly)
            CGBeginDisplayConfiguration(&cfg)
            CGConfigureDisplayOrigin(cfg, vid, Int32(fakeOrigin.x), Int32(fakeOrigin.y))
            let e2 = CGCompleteDisplayConfiguration(cfg, .forAppOnly)
            print("\nE: monitor falso espeja la virtual: \(e == .success ? "ok" : "error \(e.rawValue)"), posición \(e2 == .success ? "ok" : "error \(e2.rawValue)")")
            try? await Task.sleep(for: .milliseconds(1500))
            await report("caso E con Tinybook en lugar del monitor falso")
            if let vs2 = NSScreen.screens.first(where: { ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == vid }) {
                w.setFrame(NSRect(x: vs2.frame.midX - 200, y: vs2.frame.midY - 140, width: 400, height: 280), display: true)
            }
            try? await Task.sleep(for: .milliseconds(1500))
            await report("caso F, ventana movida a la virtual ya espejada")
            CGBeginDisplayConfiguration(&cfg)
            CGConfigureDisplayMirrorOfDisplay(cfg, fakeID, kCGNullDirectDisplay)
            e = CGCompleteDisplayConfiguration(cfg, .forAppOnly)
            try? await Task.sleep(for: .milliseconds(1500))
            await report("caso E, espejo deshecho")
            let fs = NSScreen.screens.first { ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == fakeID }
            w.setFrame(fs.map { NSRect(x: $0.frame.midX - 200, y: $0.frame.midY - 140, width: 400, height: 280) } ?? saved, display: true)
            tinybook.destroy()
            try? await Task.sleep(for: .milliseconds(1500))
            await report("caso E, ventana devuelta y virtual quitada")
        }
        if args.contains("--only-d") {
            // Caso D: el monitor falso pasa a ser el principal (sin virtual) y después se lo reemplaza como en A.
            var cfg: CGDisplayConfigRef?
            CGBeginDisplayConfiguration(&cfg)
            CGConfigureDisplayOrigin(cfg, fakeID, 0, 0)
            CGConfigureDisplayOrigin(cfg, builtin, -Int32(CGDisplayBounds(builtin).width), 0)
            let e = CGCompleteDisplayConfiguration(cfg, .forAppOnly)
            print("\nmonitor falso como principal: \(e == .success ? "ok" : "error \(e.rawValue)")")
            try? await Task.sleep(for: .milliseconds(1500))
            await report("caso D, falso principal sin virtual")
            await runCase("caso D", mirroredBy: fakeID)
        }
        for w in windows { w.close() }
        fake = nil
        try? await Task.sleep(for: .milliseconds(1500))
        await report("fin")
        exit(0)
    }
}
