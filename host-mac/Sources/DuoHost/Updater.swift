import AppKit
import Security
import DuoCore

/// Actualizador propio (sin Sparkle ni Developer ID). Busca el release de Mac más nuevo en GitHub, pide permiso,
/// baja el DMG, verifica que la app nueva esté firmada con **el mismo certificado** que la que corre y la reemplaza.
///
/// - Releases por plataforma: los del Mac llevan el tag `mac-v<versión>` y los de Windows `win-v<versión>`
///   (host-win/internal/update). Se listan los releases y se toma el `mac-v` más nuevo que traiga un DMG.
/// - Sin cuarentena: el DMG lo baja URLSession (la app no declara LSFileQuarantineEnabled), así que Gatekeeper no
///   vuelve a pedir "Abrir de todas formas". La notarización solo importa en la primera instalación desde el navegador.
/// - Seguridad: la versión nueva tiene que cumplir el designated requirement de la app actual
///   (`identifier "io.github.sshlpe.tinybook" and certificate leaf = H"…"`). Publicar una actualización exige el
///   acceso al repo **y** el .p12. Además tiene que ser una versión mayor que la actual.
/// - Quién da el permiso: en el Mac, el diálogo; a distancia, el teléfono emparejado y autenticado (host.update),
///   cuando la app del teléfono es más nueva que la del Mac (protocolo.md §5).
/// - Reemplazo: un script espera a que la app salga, cambia el bundle con dos `mv` en el mismo volumen (restaura el
///   viejo si falla) y la vuelve a abrir. El resultado queda en `updateResult` (defaults) y se avisa al arrancar.
/// - Los diálogos no son modales: `runModal` frenaría los Timer de la sesión, y la app puede estar sola en casa
///   mientras alguien se conecta desde el teléfono.
///
/// Pruebas: DUO_UPDATE_API=<url de un JSON con la forma de /releases> cambia el origen (make test-update);
/// `DuoHost --verify-update <dmg>` verifica un DMG contra la firma de esta app sin instalar nada.
final class Updater: NSObject {
    struct Release {
        let version: String
        let notes: String
        let dmg: URL
        let size: Int
        let page: URL
    }

    enum Failure: LocalizedError {
        case unsigned, notWritable(String), translocated, network(String), badRelease(String), signature(String), mount(String), busy
        var errorDescription: String? {
            switch self {
            case .unsigned: return "esta copia no está firmada con el certificado de Tinybook (build de desarrollo)"
            case .notWritable(let p): return "no hay permiso para escribir en \(p)"
            case .translocated: return "la app corre desde una ubicación temporal de macOS: muévela a Aplicaciones"
            case .network(let m): return "no se pudo descargar: \(m)"
            case .badRelease(let m): return "el release no sirve: \(m)"
            case .signature(let m): return "la firma de la versión nueva no coincide con la de esta app (\(m))"
            case .mount(let m): return "no se pudo abrir el DMG: \(m)"
            case .busy: return "ya hay una actualización en curso"
            }
        }
    }

    static let repo = "sshlpe/macbook-duo"
    static let bundleId = "io.github.sshlpe.tinybook"
    static let tagPrefix = "mac-v"
    private static let checkEvery: TimeInterval = 24 * 3600

    let current = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "0"
    /// Versión nueva encontrada (se muestra en el menú).
    private(set) var available: Release?
    /// Lo que está haciendo, para el menú ("Descargando…"). nil si nada.
    private(set) var status: String?
    /// Nombre del dispositivo conectado, si hay sesión: se avisa que se cortará.
    var activeSession: () -> String? = { nil }
    var onChange: () -> Void = {}
    private var timer: Timer?
    private let defaults = UserDefaults.standard
    /// Diálogos abiertos (no modales): se guardan para que no se liberen y para cerrarlos si el teléfono actualiza.
    private var alerts: [NSAlert: [() -> Void]] = [:]

    private var api: URL {
        ProcessInfo.processInfo.environment["DUO_UPDATE_API"].flatMap(URL.init(string:))
            ?? URL(string: "https://api.github.com/repos/\(Self.repo)/releases?per_page=30")!
    }
    private var releasesPage: URL { URL(string: "https://github.com/\(Self.repo)/releases")! }

    /// Si esta copia se puede actualizar sola (certificado propio, ruta escribible). Va en pair.ok.host.canUpdate.
    var canSelfUpdate: Bool {
        (try? Self.ownRequirement()) != nil && (try? Self.checkReplaceable(Bundle.main.bundleURL)) != nil
    }

    // MARK: revisar

    /// Solo en la app empaquetada; con DUO_SERVER (desarrollo) no revisa sola, salvo que se pida desde el menú.
    func start() {
        reportLastResult()
        guard Bundle.main.bundleIdentifier == Self.bundleId,
              ProcessInfo.processInfo.environment["DUO_SERVER"] == nil || ProcessInfo.processInfo.environment["DUO_UPDATE_API"] != nil
        else { return }
        DispatchQueue.main.asyncAfter(deadline: .now() + 15) { [weak self] in self?.check(userInitiated: false) }
        timer = Timer.scheduledTimer(withTimeInterval: Self.checkEvery, repeats: true) { [weak self] _ in
            self?.check(userInitiated: false)
        }
    }

    /// userInitiated: desde el menú. Ahí siempre se muestra el resultado; en la revisión automática solo se pregunta
    /// una vez por versión y nunca con una sesión abierta (queda en el menú).
    func check(userInitiated: Bool) {
        guard status == nil else { return }
        setStatus("Buscando actualizaciones…")
        Task { @MainActor in
            let r: Release?
            do { r = try await refresh(); setStatus(nil) }
            catch {
                setStatus(nil)
                duoLog("actualización: no se pudo revisar: \(error.localizedDescription)")
                if userInitiated { show("No se pudo buscar actualizaciones", error.localizedDescription) }
                return
            }
            guard let r else {
                if userInitiated { show("Tinybook está al día", "Tienes la versión \(current), que es la última.") }
                return
            }
            if userInitiated {
                prompt(r)
            } else if defaults.string(forKey: "updateSkip") != r.version,
                      defaults.string(forKey: "updateAsked") != r.version, activeSession() == nil {
                defaults.set(r.version, forKey: "updateAsked")
                prompt(r)
            }
        }
    }

    /// Lee GitHub y deja `available` al día. Devuelve la versión nueva, o nil si la instalada es la última.
    @MainActor private func refresh() async throws -> Release? {
        let r = try await fetchLatest()
        guard let r, Self.isNewer(r.version, than: current) else {
            available = nil
            duoLog("actualización: \(current) es la última\(r.map { " (\($0.version) en GitHub)" } ?? "")")
            return nil
        }
        available = r
        duoLog("actualización: hay \(r.version) (tienes \(current))")
        return r
    }

    /// El release `mac-v` más nuevo con DMG (sin borradores ni prereleases). nil si no hay ninguno.
    private func fetchLatest() async throws -> Release? {
        var req = URLRequest(url: api, timeoutInterval: 20)
        req.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        req.setValue("Tinybook/\(current)", forHTTPHeaderField: "User-Agent")
        let (data, resp) = try await URLSession.shared.data(for: req)
        guard (resp as? HTTPURLResponse)?.statusCode == 200 else {
            throw Failure.network("GitHub respondió \((resp as? HTTPURLResponse)?.statusCode ?? 0)")
        }
        guard let list = try JSONSerialization.jsonObject(with: data) as? [[String: Any]] else {
            throw Failure.badRelease("la lista de releases no tiene el formato esperado")
        }
        let releases: [Release] = list.compactMap { j in
            guard j["draft"] as? Bool != true, j["prerelease"] as? Bool != true,
                  let tag = j["tag_name"] as? String, tag.hasPrefix(Self.tagPrefix),
                  let assets = j["assets"] as? [[String: Any]],
                  let dmg = assets.first(where: { ($0["name"] as? String)?.hasSuffix(".dmg") == true }),
                  let url = (dmg["browser_download_url"] as? String).flatMap(URL.init(string:)),
                  url.scheme == "https" || url.host == "127.0.0.1" // 127.0.0.1: make test-update
            else { return nil }
            return Release(version: String(tag.dropFirst(Self.tagPrefix.count)), notes: j["body"] as? String ?? "",
                           dmg: url, size: dmg["size"] as? Int ?? 0,
                           page: (j["html_url"] as? String).flatMap(URL.init(string:)) ?? releasesPage)
        }
        return releases.max { Self.isNewer($1.version, than: $0.version) }
    }

    /// Compara versiones numéricas (0.10.0 > 0.9.1). Lo que no es número cuenta como 0.
    static func isNewer(_ a: String, than b: String) -> Bool {
        let pa = a.split(separator: ".").map { Int($0) ?? 0 }, pb = b.split(separator: ".").map { Int($0) ?? 0 }
        for i in 0..<max(pa.count, pb.count) {
            let x = i < pa.count ? pa[i] : 0, y = i < pb.count ? pb[i] : 0
            if x != y { return x > y }
        }
        return false
    }

    // MARK: desde el teléfono

    /// host.update: el teléfono pide buscar o instalar. `report` manda host.update.state por la sesión.
    /// install no pregunta en el Mac: el permiso lo da el dispositivo emparejado que lo pidió.
    func remote(_ action: HostUpdateAction, from device: String, report: @escaping (HostUpdateState) -> Void) {
        Task { @MainActor in
            guard status == nil else { report(HostUpdateState(state: .failed, message: Failure.busy.localizedDescription)); return }
            let r: Release?
            do {
                if action == .install, let a = available { r = a } else {
                    report(HostUpdateState(state: .checking))
                    r = try await refresh()
                }
            } catch {
                report(HostUpdateState(state: .failed, message: error.localizedDescription)); return
            }
            guard let r else { report(HostUpdateState(state: .current, version: current)); return }
            do { _ = try Self.ownRequirement(); try Self.checkReplaceable(Bundle.main.bundleURL) }
            catch { report(HostUpdateState(state: .unsupported, version: r.version, message: error.localizedDescription)); return }
            guard action == .install else { report(HostUpdateState(state: .available, version: r.version)); return }

            duoLog("actualización: \(device) pidió instalar \(r.version) desde el teléfono")
            closeAlerts()
            do {
                try await perform(r) { report($0) }
            } catch {
                setStatus(nil)
                duoLog("actualización: falló: \(error.localizedDescription)")
                report(HostUpdateState(state: .failed, version: r.version, message: error.localizedDescription))
            }
        }
    }

    // MARK: preguntar (en el Mac)

    /// Desde el menú, cuando ya hay una versión encontrada.
    func promptAvailable() { if let r = available { prompt(r) } else { check(userInitiated: true) } }

    private func prompt(_ r: Release) {
        var text = "Tienes la versión \(current)."
        if let who = activeSession() { text += " La sesión con \(who) se va a cortar mientras se actualiza." }
        // Solo las novedades: make publish pone las instrucciones de instalación después de una línea ---.
        let notes = (r.notes.components(separatedBy: "\n---").first ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if !notes.isEmpty { text += "\n\n" + (notes.count > 700 ? String(notes.prefix(700)) + "…" : notes) }
        show("Tinybook \(r.version) está disponible", text, buttons: [
            ("Actualizar", { [weak self] in self?.installFromMenu(r) }),
            ("Más tarde", {}),
            ("Saltar esta versión", { [weak self] in
                self?.defaults.set(r.version, forKey: "updateSkip"); duoLog("actualización: \(r.version) saltada")
            }),
        ])
    }

    private func installFromMenu(_ r: Release) {
        Task { @MainActor in
            do { try await perform(r) { _ in } }
            catch {
                setStatus(nil)
                duoLog("actualización: falló: \(error.localizedDescription)")
                manualFallback(r, reason: error.localizedDescription)
            }
        }
    }

    // MARK: instalar

    /// Baja, verifica, deja la copia junto a la app y lanza el reemplazo. Si todo sale bien, la app termina aquí.
    @MainActor private func perform(_ r: Release, progress: (HostUpdateState) -> Void) async throws {
        guard status == nil else { throw Failure.busy }
        let target = Bundle.main.bundleURL
        let work = FileManager.default.temporaryDirectory.appendingPathComponent("tinybook-update-\(UUID().uuidString.prefix(8))")
        do {
            let requirement = try Self.ownRequirement()
            try Self.checkReplaceable(target)
            try FileManager.default.createDirectory(at: work, withIntermediateDirectories: true)

            setStatus("Descargando Tinybook \(r.version)…")
            progress(HostUpdateState(state: .downloading, version: r.version))
            let dmg = try await download(r, to: work)

            setStatus("Verificando Tinybook \(r.version)…")
            let staged = target.deletingLastPathComponent().appendingPathComponent(".Tinybook-\(r.version)-update.app")
            try await Task.detached { try Self.stage(dmg: dmg, version: r.version, requirement: requirement, to: staged, work: work) }.value

            duoLog("actualización: \(r.version) verificada; se reemplaza \(target.path) y se reinicia")
            try Self.launchSwap(target: target, staged: staged, version: r.version, work: work)
            progress(HostUpdateState(state: .installing, version: r.version))
            // Un respiro para que el último mensaje salga por el canal antes de cerrar.
            try? await Task.sleep(for: .milliseconds(300))
            NSApp.terminate(nil)
        } catch {
            try? FileManager.default.removeItem(at: work)
            throw error
        }
    }

    private func download(_ r: Release, to dir: URL) async throws -> URL {
        let (tmp, resp) = try await URLSession.shared.download(from: r.dmg)
        guard (resp as? HTTPURLResponse)?.statusCode == 200 else {
            throw Failure.network("respuesta \((resp as? HTTPURLResponse)?.statusCode ?? 0)")
        }
        let dest = dir.appendingPathComponent("Tinybook-\(r.version).dmg")
        try FileManager.default.moveItem(at: tmp, to: dest)
        let size = (try? dest.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0
        if r.size > 0, size != r.size { throw Failure.network("tamaño \(size) en vez de \(r.size)") }
        return dest
    }

    /// El designated requirement de la app que corre. Un build ad-hoc tiene un requisito por cdhash, que ninguna
    /// versión nueva puede cumplir: ahí no hay actualizador.
    static func ownRequirement() throws -> SecRequirement {
        var code: SecCode?, staticCode: SecStaticCode?, req: SecRequirement?, text: CFString?
        guard SecCodeCopySelf([], &code) == errSecSuccess, let code,
              SecCodeCopyStaticCode(code, [], &staticCode) == errSecSuccess, let staticCode,
              SecCodeCopyDesignatedRequirement(staticCode, [], &req) == errSecSuccess, let req,
              SecRequirementCopyString(req, [], &text) == errSecSuccess, let text
        else { throw Failure.unsigned }
        let s = text as String
        guard s.contains("certificate leaf"), s.contains(bundleId) else { throw Failure.unsigned }
        return req
    }

    static func checkReplaceable(_ app: URL) throws {
        if app.path.contains("/AppTranslocation/") { throw Failure.translocated }
        let parent = app.deletingLastPathComponent().path
        guard FileManager.default.isWritableFile(atPath: parent),
              FileManager.default.isWritableFile(atPath: app.path) else { throw Failure.notWritable(parent) }
    }

    /// Monta el DMG, verifica la app contra `requirement`, comprueba bundle id y versión y la copia a `staged`
    /// (junto a la app actual, en el mismo volumen, para que el cambio sea un rename). Vuelve a verificar la copia.
    static func stage(dmg: URL, version: String?, requirement: SecRequirement, to staged: URL, work: URL) throws {
        let mnt = work.appendingPathComponent("mnt")
        try FileManager.default.createDirectory(at: mnt, withIntermediateDirectories: true)
        try run("/usr/bin/hdiutil", ["attach", "-nobrowse", "-readonly", "-noautoopen", "-quiet", "-mountpoint", mnt.path, dmg.path],
                fail: Failure.mount)
        defer { _ = try? run("/usr/bin/hdiutil", ["detach", "-force", "-quiet", mnt.path], fail: Failure.mount) }

        let app = mnt.appendingPathComponent("Tinybook.app")
        try verify(app, requirement: requirement, version: version)
        try? FileManager.default.removeItem(at: staged)
        try run("/usr/bin/ditto", [app.path, staged.path], fail: { Failure.notWritable(staged.deletingLastPathComponent().path + " (\($0))") })
        do { try verify(staged, requirement: requirement, version: version) }
        catch { try? FileManager.default.removeItem(at: staged); throw error }
    }

    static func verify(_ app: URL, requirement: SecRequirement, version: String?) throws {
        guard let info = Bundle(url: app)?.infoDictionary else { throw Failure.badRelease("el DMG no trae Tinybook.app") }
        guard info["CFBundleIdentifier"] as? String == bundleId else { throw Failure.badRelease("otro bundle id") }
        if let version, info["CFBundleShortVersionString"] as? String != version {
            throw Failure.badRelease("la app dice \(info["CFBundleShortVersionString"] ?? "?"), el release \(version)")
        }
        var code: SecStaticCode?
        guard SecStaticCodeCreateWithPath(app as CFURL, [], &code) == errSecSuccess, let code else {
            throw Failure.signature("no se pudo leer")
        }
        let flags = SecCSFlags(rawValue: kSecCSCheckAllArchitectures | kSecCSCheckNestedCode | kSecCSStrictValidate)
        var err: Unmanaged<CFError>?
        let st = SecStaticCodeCheckValidityWithErrors(code, flags, requirement, &err)
        guard st == errSecSuccess else {
            throw Failure.signature((err?.takeRetainedValue()).map { CFErrorCopyDescription($0) as String } ?? "OSStatus \(st)")
        }
    }

    /// Script desacoplado de la app: espera a que salga, cambia el bundle y la reabre.
    private static func launchSwap(target: URL, staged: URL, version: String, work: URL) throws {
        let script = """
            pid="$1"; target="$2"; staged="$3"; version="$4"; work="$5"
            for i in $(seq 1 100); do kill -0 "$pid" 2>/dev/null || break; sleep 0.1; done
            old="$target.old-$$"
            if mv "$target" "$old" 2>"$work/err"; then
              if mv "$staged" "$target" 2>>"$work/err"; then
                rm -rf "$old"
                defaults write \(bundleId) updateResult "ok:$version"
              else
                mv "$old" "$target"
                defaults write \(bundleId) updateResult "fail:$version:$(head -c 300 "$work/err")"
              fi
            else
              defaults write \(bundleId) updateResult "fail:$version:$(head -c 300 "$work/err")"
            fi
            rm -rf "$staged" "$work"
            open "$target"
            """
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/bin/sh")
        p.arguments = ["-c", script, "tinybook-update", String(getpid()), target.path, staged.path, version, work.path]
        try p.run()
    }

    // MARK: avisos

    /// Lo que dejó el script de la actualización anterior.
    private func reportLastResult() {
        guard let r = defaults.string(forKey: "updateResult") else { return }
        defaults.removeObject(forKey: "updateResult")
        let parts = r.split(separator: ":", maxSplits: 2).map(String.init)
        if parts.first == "ok" {
            duoLog("actualización: instalada \(parts.count > 1 ? parts[1] : "?")")
        } else {
            let why = parts.count > 2 ? parts[2].trimmingCharacters(in: .whitespacesAndNewlines) : "?"
            duoLog("actualización: el reemplazo falló: \(why)")
            DispatchQueue.main.async {
                self.manualFallback(nil, reason: "macOS no dejó reemplazar la app (\(why)). Si pidió el permiso de " +
                                    "Gestión de apps, dalo a Tinybook en Ajustes → Privacidad y seguridad y vuelve a intentarlo.")
            }
        }
    }

    private func manualFallback(_ r: Release?, reason: String) {
        show("No se pudo actualizar automáticamente",
             "\(reason.prefix(1).uppercased() + reason.dropFirst()).\n\nPuedes bajar el DMG desde GitHub e instalarlo a mano.",
             buttons: [("Abrir la página del release", { [weak self] in NSWorkspace.shared.open(r?.page ?? self?.releasesPage ?? URL(string: "https://github.com")!) }),
                       ("Cerrar", {})])
    }

    /// Diálogo no modal, encima de todo. Cada botón cierra el diálogo y corre su acción.
    private func show(_ title: String, _ text: String, buttons: [(String, () -> Void)] = [("OK", {})]) {
        let a = NSAlert()
        a.messageText = title
        a.informativeText = text
        for (i, (label, _)) in buttons.enumerated() {
            let b = a.addButton(withTitle: label)
            b.tag = i
            b.target = self
            b.action = #selector(alertButton(_:))
        }
        alerts[a] = buttons.map(\.1)
        a.layout()
        a.window.level = .floating
        a.window.center()
        NSApp.activate(ignoringOtherApps: true)
        a.window.makeKeyAndOrderFront(nil)
    }

    @objc private func alertButton(_ sender: NSButton) {
        guard let (a, actions) = alerts.first(where: { $0.key.window === sender.window }) else { return }
        a.window.orderOut(nil)
        alerts[a] = nil
        if sender.tag < actions.count { actions[sender.tag]() }
    }

    private func closeAlerts() {
        for a in alerts.keys { a.window.orderOut(nil) }
        alerts.removeAll()
    }

    private func setStatus(_ s: String?) { status = s; onChange() }

    @discardableResult
    private static func run(_ tool: String, _ args: [String], fail: (String) -> Failure) throws -> String {
        let p = Process(), out = Pipe()
        p.executableURL = URL(fileURLWithPath: tool)
        p.arguments = args
        p.standardOutput = out
        p.standardError = out
        try p.run()
        let data = out.fileHandleForReading.readDataToEndOfFile()
        p.waitUntilExit()
        let text = String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
        guard p.terminationStatus == 0 else { throw fail(text.isEmpty ? "código \(p.terminationStatus)" : text) }
        return text
    }
}

/// `DuoHost --verify-update <dmg>`: verifica un DMG contra la firma de esta app, sin instalar nada. Sale 0 si sirve.
enum UpdaterSelfTest {
    static func runIfRequested() {
        let args = CommandLine.arguments
        guard let i = args.firstIndex(of: "--verify-update"), i + 1 < args.count else { return }
        let dmg = URL(fileURLWithPath: args[i + 1])
        let work = FileManager.default.temporaryDirectory.appendingPathComponent("tinybook-verify-\(getpid())")
        defer { try? FileManager.default.removeItem(at: work) }
        do {
            let req = try Updater.ownRequirement()
            try FileManager.default.createDirectory(at: work, withIntermediateDirectories: true)
            try Updater.stage(dmg: dmg, version: nil, requirement: req, to: work.appendingPathComponent("Tinybook.app"), work: work)
            print("ok: \(dmg.lastPathComponent) cumple la firma de esta app")
            exit(0)
        } catch {
            print("rechazado: \(error.localizedDescription)")
            exit(1)
        }
    }
}
