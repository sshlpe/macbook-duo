// Primitivas de docs/seguridad.md. Mismo formato que host-mac/Sources/DuoHost/Crypto.swift.
import { AUTH_CONTEXT, SIGNAL_HKDF_INFO } from "./protocol.gen";

const enc = new TextEncoder();

export function b64url(bytes: ArrayBuffer | Uint8Array): string {
  const u = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  let s = "";
  for (const b of u) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export function fromB64url(s: string): Uint8Array<ArrayBuffer> {
  const pad = s.length % 4 === 0 ? "" : "=".repeat(4 - (s.length % 4));
  const bin = atob(s.replace(/-/g, "+").replace(/_/g, "/") + pad);
  return Uint8Array.from(bin, (c) => c.charCodeAt(0));
}

/** signalKey = HKDF-SHA256(roomSecret, salt vacío, info = SIGNAL_HKDF_INFO) como clave HMAC. */
export async function signalKey(roomSecretB64: string): Promise<CryptoKey> {
  const ikm = await crypto.subtle.importKey("raw", fromB64url(roomSecretB64), "HKDF", false, ["deriveKey"]);
  return crypto.subtle.deriveKey(
    { name: "HKDF", hash: "SHA-256", salt: new Uint8Array(0), info: enc.encode(SIGNAL_HKDF_INFO) },
    ikm,
    { name: "HMAC", hash: "SHA-256", length: 256 },
    false,
    ["sign"],
  );
}

/** Firma de la URL de señalización: HMAC(signalKey, "macId|role|ts"). */
export async function signalSignature(key: CryptoKey, macId: string, role: "viewer" | "status", ts: number): Promise<string> {
  return b64url(await crypto.subtle.sign("HMAC", key, enc.encode(`${macId}|${role}|${ts}`)));
}

/** Par de claves del dispositivo: la privada no se puede exportar (vive solo en IndexedDB). */
export function generateDeviceKey(): Promise<CryptoKeyPair> {
  return crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"]);
}

export async function exportPublicKey(pair: CryptoKeyPair): Promise<string> {
  return b64url(await crypto.subtle.exportKey("spki", pair.publicKey));
}

/** "duo-auth-v1|<nonce>|<fingerprint del viewer>|<fingerprint del host>", firmado con ECDSA P-256 (r||s). */
export async function signAuth(pair: CryptoKeyPair, nonce: string, viewerFp: string, hostFp: string): Promise<string> {
  const msg = enc.encode(`${AUTH_CONTEXT}|${nonce}|${viewerFp}|${hostFp}`);
  return b64url(await crypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, pair.privateKey, msg));
}

/** Fingerprint DTLS SHA-256 declarado en un SDP, en mayúsculas. */
export function fingerprint(sdp: string | undefined): string | null {
  const m = sdp?.match(/a=fingerprint:sha-256 ([0-9A-Fa-f:]+)/);
  return m ? m[1].toUpperCase() : null;
}
