import DuoCore
import Foundation
import Security

/// Identidad del Mac (macId + roomSecret) y dispositivos emparejados, guardados en el Keychain.
struct HostIdentity: Codable {
    var macId: String      // 16 bytes aleatorios en hex: nombre del Room
    var roomSecret: String // 32 bytes en base64url: solo viaja en el QR

    static func generate() -> HostIdentity {
        HostIdentity(macId: DuoCrypto.randomBytes(16).hex, roomSecret: DuoCrypto.randomBytes(32).base64URL)
    }

    var signalKey: Data { DuoCrypto.signalKey(roomSecret: Data(base64URL: roomSecret)!) }
}

struct PairedDevice: Codable, Equatable {
    var deviceId: String
    var name: String
    var publicKey: String // SPKI DER en base64url
    var addedAt: Date
    var lastSeen: Date?
}

final class Store {
    private let service = AppID.bundle

    private(set) var identity: HostIdentity
    private(set) var devices: [PairedDevice]

    init() {
        let t0 = Date()
        defer { duoLog(String(format: "llavero: identidad y dispositivos leídos en %.0f ms", Date().timeIntervalSince(t0) * 1000)) }
        Store.migrateLegacy(to: service)
        identity = Store.load(service: service, account: "identity") ?? {
            let id = HostIdentity.generate()
            Store.save(id, service: AppID.bundle, account: "identity")
            duoLog("identidad nueva del Mac: \(id.macId.prefix(8))…")
            return id
        }()
        devices = Store.load(service: service, account: "devices") ?? []
    }

    func device(_ id: String) -> PairedDevice? { devices.first { $0.deviceId == id } }

    func add(_ d: PairedDevice) {
        devices.removeAll { $0.deviceId == d.deviceId }
        devices.append(d)
        Store.save(devices, service: service, account: "devices")
    }

    func touch(_ id: String) {
        guard let i = devices.firstIndex(where: { $0.deviceId == id }) else { return }
        devices[i].lastSeen = Date()
        Store.save(devices, service: service, account: "devices")
    }

    func revoke(_ id: String) {
        devices.removeAll { $0.deviceId == id }
        Store.save(devices, service: service, account: "devices")
    }

    /// macId y roomSecret nuevos: el Room anterior queda huérfano y todos los dispositivos deben re-emparejarse.
    func regenerate() {
        identity = .generate()
        devices = []
        Store.save(identity, service: service, account: "identity")
        Store.save(devices, service: service, account: "devices")
    }

    // MARK: Keychain (contraseña genérica con el JSON del valor)

    /// Lo guardado por "MacBook Duo" (servicio dev.macbookduo.host) pasa al servicio nuevo, para no tener que
    /// re-emparejar. Leer el ítem viejo hace que el Llavero pregunte una vez. Si se deniega, no se genera
    /// nada aquí: Store genera una identidad nueva (habrá que re-emparejar) y el ítem viejo queda intacto.
    private static func migrateLegacy(to service: String) {
        guard devDir == nil else { return }
        for account in ["identity", "devices"] {
            let old: [String: Any] = [kSecClass as String: kSecClassGenericPassword,
                                      kSecAttrService as String: AppID.legacyBundle, kSecAttrAccount as String: account]
            var probe = old
            probe[kSecReturnAttributes as String] = true // solo atributos: no pregunta
            guard SecItemCopyMatching(probe as CFDictionary, nil) == errSecSuccess else { continue }
            var current = old
            current[kSecAttrService as String] = service
            if SecItemCopyMatching(current as CFDictionary, nil) == errSecSuccess { continue } // ya migrado
            var read = old
            read[kSecReturnData as String] = true
            var out: CFTypeRef?
            let st = SecItemCopyMatching(read as CFDictionary, &out)
            guard st == errSecSuccess, let data = out as? Data else {
                duoLog("migración: no se pudo leer \(account) de \(AppID.legacyBundle) en el Llavero (\(st))")
                continue
            }
            var add = current
            add[kSecValueData as String] = data
            add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            let s = SecItemAdd(add as CFDictionary, nil)
            guard s == errSecSuccess else { duoLog("migración: no se pudo guardar \(account) (\(s))"); continue }
            // El ítem viejo suele no poder borrarse (-25244: su dueño en el ACL es la app vieja); queda inerte y se
            // puede borrar a mano en Acceso a Llaveros.
            let d = SecItemDelete(old as CFDictionary)
            duoLog("migración: \(account) pasó del Llavero de \(AppID.legacyBundle)"
                   + (d == errSecSuccess ? "" : "; el viejo queda (\(d)), se puede borrar en Acceso a Llaveros"))
        }
    }

    /// Solo desarrollo: DUO_STORE_DIR guarda en archivos en vez del Keychain, para pruebas automáticas
    /// con binarios sin firma estable (que harían aparecer diálogos del Llavero).
    private static let devDir = ProcessInfo.processInfo.environment["DUO_STORE_DIR"].map { URL(fileURLWithPath: $0) }

    private static func load<T: Decodable>(service: String, account: String) -> T? {
        let dec = JSONDecoder()
        dec.dateDecodingStrategy = .iso8601
        if let dir = devDir {
            return (try? Data(contentsOf: dir.appendingPathComponent("\(account).json"))).flatMap { try? dec.decode(T.self, from: $0) }
        }
        let q: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service,
                                kSecAttrAccount as String: account, kSecReturnData as String: true]
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let data = out as? Data else { return nil }
        return try? dec.decode(T.self, from: data)
    }

    private static func save<T: Encodable>(_ value: T, service: String, account: String) {
        let enc = JSONEncoder()
        enc.dateEncodingStrategy = .iso8601
        guard let data = try? enc.encode(value) else { return }
        if let dir = devDir {
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            let url = dir.appendingPathComponent("\(account).json")
            try? data.write(to: url, options: .atomic)
            try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: url.path)
            return
        }
        let q: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service,
                                kSecAttrAccount as String: account]
        let status = SecItemUpdate(q as CFDictionary, [kSecValueData as String: data] as CFDictionary)
        if status == errSecItemNotFound {
            var add = q
            add[kSecValueData as String] = data
            add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            let s = SecItemAdd(add as CFDictionary, nil)
            if s != errSecSuccess { duoLog("Keychain: no se pudo guardar \(account) (\(s))") }
        } else if status != errSecSuccess {
            duoLog("Keychain: no se pudo actualizar \(account) (\(status))")
        }
    }
}

/// Código de emparejamiento de un solo uso, válido PAIR_CODE_TTL_S segundos.
final class PairingCode {
    let code: String
    let expires: Date
    private(set) var used = false

    init() {
        code = String(format: "%06d", Int(UInt32.random(in: 0..<1_000_000)))
        expires = Date().addingTimeInterval(TimeInterval(Proto.pairCodeTtlS))
    }

    var isValid: Bool { !used && Date() < expires }

    func consume(_ candidate: String) -> Bool {
        guard isValid, candidate.count == code.count,
              zip(candidate.utf8, code.utf8).reduce(0, { $0 | ($1.0 ^ $1.1) }) == 0 else { return false }
        used = true
        return true
    }
}
