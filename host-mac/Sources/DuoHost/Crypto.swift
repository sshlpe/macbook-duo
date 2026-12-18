import CryptoKit
import DuoCore
import Foundation

/// Primitivas de docs/seguridad.md. Mismo formato que web/src/lib/crypto.ts.
enum DuoCrypto {
    static func randomBytes(_ n: Int) -> Data {
        var d = Data(count: n)
        _ = d.withUnsafeMutableBytes { SecRandomCopyBytes(kSecRandomDefault, n, $0.baseAddress!) }
        return d
    }

    /// signalKey = HKDF-SHA256(roomSecret, salt vacío, info = SIGNAL_HKDF_INFO), 32 bytes.
    static func signalKey(roomSecret: Data) -> Data {
        let key = HKDF<SHA256>.deriveKey(inputKeyMaterial: SymmetricKey(data: roomSecret), salt: Data(),
                                         info: Data(Proto.signalHkdfInfo.utf8), outputByteCount: 32)
        return key.withUnsafeBytes { Data($0) }
    }

    /// Firma de la URL de señalización: HMAC-SHA256(signalKey, "macId|role|ts").
    static func signalSignature(signalKey: Data, macId: String, role: String, ts: Int) -> String {
        let mac = HMAC<SHA256>.authenticationCode(for: Data("\(macId)|\(role)|\(ts)".utf8), using: SymmetricKey(data: signalKey))
        return Data(mac).base64URL
    }

    /// Lo que firma el viewer: "duo-auth-v1|<nonce>|<fingerprint del viewer>|<fingerprint del host>".
    /// Con roles explícitos (no "local/remoto") cada extremo arma el mismo mensaje sin ambigüedad.
    static func authMessage(nonce: String, viewerFingerprint: String, hostFingerprint: String) -> Data {
        Data("\(Proto.authContext)|\(nonce)|\(viewerFingerprint)|\(hostFingerprint)".utf8)
    }

    /// Verifica una firma ECDSA P-256 de WebCrypto (r||s de 64 bytes) con una clave SPKI DER.
    static func verify(publicKeySPKI: Data, signatureRaw: Data, message: Data) -> Bool {
        guard let key = try? P256.Signing.PublicKey(derRepresentation: publicKeySPKI),
              let sig = try? P256.Signing.ECDSASignature(rawRepresentation: signatureRaw) else { return false }
        return key.isValidSignature(sig, for: message)
    }

    static func isValidPublicKey(_ spki: Data) -> Bool {
        (try? P256.Signing.PublicKey(derRepresentation: spki)) != nil
    }

    /// Reemplaza el byte de nivel de cada profile-level-id H.264 (los dos últimos dígitos hex).
    static func forceH264Level(_ sdp: String, level: String) -> String {
        let re = try! NSRegularExpression(pattern: "profile-level-id=([0-9a-fA-F]{4})[0-9a-fA-F]{2}")
        var out = sdp
        for m in re.matches(in: sdp, range: NSRange(sdp.startIndex..., in: sdp)).reversed() {
            guard let whole = Range(m.range, in: sdp), let prefix = Range(m.range(at: 1), in: sdp) else { continue }
            out.replaceSubrange(whole, with: "profile-level-id=\(sdp[prefix])\(level)")
        }
        return out
    }

    /// Fingerprint DTLS SHA-256 declarado en un SDP, en mayúsculas.
    static func fingerprint(inSDP sdp: String) -> String? {
        guard let r = sdp.range(of: #"a=fingerprint:sha-256 ([0-9A-Fa-f:]+)"#, options: .regularExpression) else { return nil }
        return String(sdp[r].split(separator: " ").last ?? "").uppercased()
    }
}

extension Data {
    var base64URL: String {
        base64EncodedString().replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }

    init?(base64URL s: String) {
        var b = s.replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        while b.count % 4 != 0 { b += "=" }
        self.init(base64Encoded: b)
    }

    var hex: String { map { String(format: "%02x", $0) }.joined() }
}
