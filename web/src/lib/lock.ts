// Bloqueo con Face ID / Touch ID / código del teléfono (WebAuthn, autenticador del propio teléfono).
//
// Es una puerta local: la PWA no conecta con el Mac hasta que iOS confirma al usuario (userVerification
// "required"). No hay servidor que verifique la firma: protege frente a alguien que toma el teléfono ya
// desbloqueado, que es el caso real. La clave del dispositivo (pairing) no sale nunca de IndexedDB.

const PREF = "lock";        // "1" activado, "0" desactivado, ausente = aún no se ofreció
const CRED = "lockCred";    // id de la credencial (base64url)
/** Fuera de la app más de esto: al volver se pide de nuevo. Un cambio corto de app no molesta. */
export const RELOCK_MS = 5 * 60 * 1000;

const b64u = (b: ArrayBuffer) => btoa(String.fromCharCode(...new Uint8Array(b))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const unb64u = (s: string) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
const random = (n: number) => crypto.getRandomValues(new Uint8Array(n));

// PRF: la llave de acceso entrega, solo después de la huella o Face ID, un secreto que nadie más puede obtener. Con él
// se cifran las contraseñas guardadas (unlockpass.ts). Vive en memoria mientras se está dentro de un computador.
const PRF_SALT = new TextEncoder().encode("tinybook-unlock-v1");
let prfKey: CryptoKey | null = null;
export const passKey = () => prfKey;
export function clearPassKey() { prfKey = null; }
async function keepPrf(c: PublicKeyCredential | null) {
  prfKey = null;
  try {
    const r = (c?.getClientExtensionResults() as { prf?: { results?: { first?: BufferSource } } } | undefined)?.prf?.results?.first;
    if (r) prfKey = await crypto.subtle.importKey("raw", await crypto.subtle.digest("SHA-256", r), "AES-GCM", false, ["encrypt", "decrypt"]);
  } catch { /* sin PRF: unlockpass usa su propia clave */ }
}

export function lockSupported(): boolean {
  return typeof PublicKeyCredential !== "undefined" && !!navigator.credentials;
}

/** Obligatorio: "on" si ya hay credencial; si no, "unset" (se pide activarlo antes de conectar). */
export function lockPref(): "on" | "unset" {
  return localStorage.getItem(PREF) === "1" && localStorage.getItem(CRED) ? "on" : "unset";
}

/** Crea la credencial (pide Face ID una vez). Debe llamarse desde un toque: iOS lo exige. */
export async function enableLock(): Promise<void> {
  const cred = (await navigator.credentials.create({
    publicKey: {
      rp: { name: "Tinybook" },
      user: { id: random(16), name: "Tinybook", displayName: "Tinybook" },
      challenge: random(32),
      pubKeyCredParams: [{ type: "public-key", alg: -7 }, { type: "public-key", alg: -257 }],
      authenticatorSelection: { authenticatorAttachment: "platform", userVerification: "required", residentKey: "preferred" },
      timeout: 60000,
      extensions: { prf: {} } as AuthenticationExtensionsClientInputs,
    },
  })) as PublicKeyCredential | null;
  if (!cred) throw new Error("no se creó la credencial");
  localStorage.setItem(CRED, b64u(cred.rawId));
  localStorage.setItem(PREF, "1");
}

export function disableLock() {
  localStorage.setItem(PREF, "0");
  localStorage.removeItem(CRED);
}

/** Pide Face ID (o el código). true solo si iOS confirmó al usuario (flag UV de authenticatorData). */
export async function unlock(): Promise<boolean> {
  const id = localStorage.getItem(CRED);
  if (!id) return true;
  const a = (await navigator.credentials.get({
    publicKey: {
      challenge: random(32),
      allowCredentials: [{ type: "public-key", id: unb64u(id) }],
      userVerification: "required",
      timeout: 60000,
      extensions: { prf: { eval: { first: PRF_SALT } } } as AuthenticationExtensionsClientInputs,
    },
  })) as PublicKeyCredential | null;
  const data = a && new Uint8Array((a.response as AuthenticatorAssertionResponse).authenticatorData);
  const ok = !!data && data.length > 32 && (data[32] & 0x04) !== 0; // bit UV: el usuario fue verificado
  await keepPrf(ok ? a : null);
  return ok;
}
