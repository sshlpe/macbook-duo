import AppKit
import CGVirtualDisplayBridge

/// Pantalla virtual del tamaño del área de video del Duo (E4). Mientras existe, las pantallas reales del
/// Mac la espejan: todas las ventanas pasan a vivir en un escritorio con la forma del teléfono, y se
/// encodan muchos menos píxeles que el Retina completo.
///
/// Comportamiento medido en macOS 26.6 (`DuoDisplayProbe`):
/// - Con `hiDPI = 1`, un modo declarado W×H aparece como W×H pt a 2× (2W×2H px) y también como 2W×2H a 1×.
///   macOS elige uno de los dos según su heurística, así que el modo 2× se elige a mano, y solo cuando la
///   pantalla ya está online (antes `CGDisplayCopyAllDisplayModes` devuelve nil).
/// - Con menos de ~300 k pt² (668×430 falla, 700×450 no) la pantalla nunca queda online, y el modo 2× solo se
///   puede activar con lado largo ≥ 800 pt y lado corto ≥ ~538 pt (800×538 sí, 802×520 y 798×600 no: error
///   1001), igual en vertical. `fit` agranda el área manteniendo el aspecto hasta ese mínimo: la interfaz
///   del Mac no puede verse más grande que eso.
/// - Reaplicar settings a una pantalla ya creada no sirve para redimensionar: macOS arma una lista de modos
///   con el aspecto nuevo pero sin el tamaño pedido (740×480 → 1024×664). Por eso cada tamaño es una
///   pantalla nueva (el `displayID` cambia): se crea, se le pasa el espejo y recién entonces se suelta la
///   anterior, para que las pantallas reales nunca queden sin espejo.
///
/// El espejo se aplica con `.forAppOnly`: si la app se cierra o se cae, macOS lo deshace solo. Al soltar
/// el objeto `CGVirtualDisplay` la pantalla virtual desaparece.
public final class VirtualDisplay {
    public static var available: Bool { DuoVirtualDisplayAvailable() }

    private var display: CGVirtualDisplay?
    private var serial: UInt32 = 0
    private var mirroredDisplays: Set<CGDirectDisplayID> = []
    /// Tamaño lógico en uso (puntos), ya ajustado a los límites de macOS.
    public private(set) var points = CGSize.zero
    public var displayID: CGDirectDisplayID? { display.map { CGDirectDisplayID($0.displayID) } }

    /// Framebuffer máximo (px). Cuadrado para que quepan tanto horizontal como vertical (libro) a 2×.
    private static let maxPixels: UInt32 = 3840
    /// Mínimo para que macOS active el modo 2× (medido; ver arriba).
    private static let minLong: CGFloat = 800, minShort: CGFloat = 540

    public init() {}

    /// Ajusta un tamaño pedido a lo que macOS acepta: área mínima, máximo del framebuffer a 2× y pares.
    public static func fit(_ requested: CGSize) -> CGSize {
        var w = max(requested.width, 1), h = max(requested.height, 1)
        let up = max(1, minLong / max(w, h), minShort / min(w, h))
        w *= up; h *= up
        let maxPt = CGFloat(maxPixels / 2)
        if w > maxPt || h > maxPt { let f = maxPt / max(w, h); w *= f; h *= f }
        return CGSize(width: CGFloat((Int(w.rounded(.up)) + 1) & ~1), height: CGFloat((Int(h.rounded(.up)) + 1) & ~1))
    }

    /// Deja la pantalla virtual en `requested` puntos (HiDPI 2×) y, si `mirror`, hace que las pantallas
    /// reales la espejen. Si ya tiene ese tamaño no hace nada. Devuelve false si la API no está o la
    /// pantalla no quedó online; en ese caso no queda ninguna pantalla virtual y el llamador debe volver
    /// a capturar la pantalla real.
    @MainActor
    public func apply(points requested: CGSize, mirror: Bool = true) async -> Bool {
        guard Self.available else { duoLog("pantalla virtual: API no disponible en este macOS"); return false }
        let size = Self.fit(requested)
        if display != nil, size == points { return true }
        let w = UInt32(size.width), h = UInt32(size.height)
        let t0 = Date()

        // Número de serie alternado: la anterior sigue viva (y espejada) hasta que la nueva está lista.
        serial = serial % 2 + 1
        let d = CGVirtualDisplayDescriptor()
        d.name = "MacBook Duo"
        d.maxPixelsWide = Self.maxPixels
        d.maxPixelsHigh = Self.maxPixels
        // ~220 px por pulgada (un Retina): con esto macOS considera la pantalla HiDPI.
        d.sizeInMillimeters = CGSize(width: 25.4 * Double(w * 2) / 220, height: 25.4 * Double(h * 2) / 220)
        d.vendorID = 0x4455 // "DU"
        d.productID = 0x0001
        d.serialNum = serial
        d.queue = DispatchQueue.main
        d.terminationHandler = { _, _ in duoLog("pantalla virtual: terminada por el sistema") }
        guard let vd = CGVirtualDisplay(descriptor: d) else {
            duoLog("pantalla virtual: no se pudo crear"); destroy(); return false
        }
        let settings = CGVirtualDisplaySettings()
        settings.hiDPI = 1
        settings.modes = [CGVirtualDisplayMode(width: w, height: h, refreshRate: 60)]
        guard vd.apply(settings) else {
            duoLog("pantalla virtual: macOS rechazó \(w)×\(h)"); destroy(); return false
        }
        let id = CGDirectDisplayID(vd.displayID)

        // Esperar a que quede online con el modo 2× en la lista (normalmente ~350 ms).
        var mode: CGDisplayMode?
        for _ in 0..<60 {
            if CGDisplayIsOnline(id) != 0, let m = Self.hiDPIMode(id, Int(w), Int(h)) { mode = m; break }
            try? await Task.sleep(for: .milliseconds(50))
        }
        guard let mode else {
            duoLog("pantalla virtual: \(w)×\(h) no quedó online"); destroy(); return false
        }
        var cfg: CGDisplayConfigRef?
        CGBeginDisplayConfiguration(&cfg)
        CGConfigureDisplayWithDisplayMode(cfg, id, mode, nil)
        let reals = mirror ? Self.realDisplays(excluding: [id, displayID ?? 0]) : []
        for r in reals { CGConfigureDisplayMirrorOfDisplay(cfg, r, id) }
        let err = CGCompleteDisplayConfiguration(cfg, .forAppOnly)
        guard err == .success else {
            CGCancelDisplayConfiguration(cfg)
            duoLog("pantalla virtual: macOS no aplicó \(w)×\(h) a 2× (error \(err.rawValue))"); destroy(); return false
        }
        mirroredDisplays = Set(reals)

        display = vd // suelta la anterior: ya nadie la espeja
        points = size
        duoLog(String(format: "pantalla virtual %u: %u×%u pt (pedido %.0f×%.0f), %d×%d px, espejo de %d, %.0f ms",
                      id, w, h, requested.width, requested.height, mode.pixelWidth, mode.pixelHeight,
                      mirroredDisplays.count, Date().timeIntervalSince(t0) * 1000))
        return true
    }

    private static func hiDPIMode(_ id: CGDirectDisplayID, _ w: Int, _ h: Int) -> CGDisplayMode? {
        let opts = [kCGDisplayShowDuplicateLowResolutionModes: true] as CFDictionary
        let modes = CGDisplayCopyAllDisplayModes(id, opts) as? [CGDisplayMode] ?? []
        return modes.first { $0.width == w && $0.height == h && $0.pixelWidth == w * 2 }
    }

    /// Las pantallas que espejarán la virtual: todas las online salvo las virtuales nuestras.
    private static func realDisplays(excluding: Set<CGDirectDisplayID>) -> [CGDirectDisplayID] {
        var ids = [CGDirectDisplayID](repeating: 0, count: 16)
        var n: UInt32 = 0
        CGGetOnlineDisplayList(16, &ids, &n)
        return ids.prefix(Int(n)).filter { !excluding.contains($0) }
    }

    /// Deshace el espejo y elimina la pantalla virtual.
    public func destroy() {
        if !mirroredDisplays.isEmpty {
            var cfg: CGDisplayConfigRef?
            CGBeginDisplayConfiguration(&cfg)
            for r in mirroredDisplays { CGConfigureDisplayMirrorOfDisplay(cfg, r, kCGNullDirectDisplay) }
            CGCompleteDisplayConfiguration(cfg, .forAppOnly)
            mirroredDisplays.removeAll()
        }
        if display != nil { duoLog("pantalla virtual: eliminada") }
        display = nil
        points = .zero
    }

    deinit { destroy() }
}
