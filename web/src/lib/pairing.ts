// Emparejamiento: el enlace del QR y su almacenamiento en IndexedDB.
//
// El enlace es https://<origen>/#pair=<base64url(JSON {v, m, s, c, n})>. Va en el fragmento para que
// nunca llegue al servidor. En iOS la app instalada no comparte almacenamiento con Safari, así que el
// QR se escanea desde dentro de la app (ver docs/seguridad.md).
import { exportPublicKey, fromB64url, generateDeviceKey } from "./crypto";

export interface PairingLink {
  macId: string;
  roomSecret: string;
  code: string;
  hostName: string;
}

export interface Pairing {
  macId: string;
  roomSecret: string;
  hostName: string;
  deviceId: string;
  deviceName: string;
  keys: CryptoKeyPair;
  publicKey: string;
  /** Código de un solo uso mientras el Mac no confirme el registro; null después de pair.ok. */
  pendingCode: string | null;
}

export function parsePairingLink(text: string): PairingLink | null {
  const m = text.trim().match(/#pair=([A-Za-z0-9_-]+)/);
  if (!m) return null;
  try {
    const p = JSON.parse(new TextDecoder().decode(fromB64url(m[1])));
    if (p.v !== 1 || !/^[0-9a-f]{32}$/.test(p.m) || typeof p.s !== "string" || !/^\d{6}$/.test(p.c)) return null;
    return { macId: p.m, roomSecret: p.s, code: p.c, hostName: typeof p.n === "string" ? p.n.slice(0, 60) : "Mac" };
  } catch {
    return null;
  }
}

export async function createPairing(link: PairingLink, deviceName = "iPhone Duo"): Promise<Pairing> {
  const keys = await generateDeviceKey();
  const pairing: Pairing = {
    macId: link.macId,
    roomSecret: link.roomSecret,
    hostName: link.hostName,
    deviceId: crypto.randomUUID(),
    deviceName,
    keys,
    publicKey: await exportPublicKey(keys),
    pendingCode: link.code,
  };
  await savePairing(pairing);
  return pairing;
}

// ---- IndexedDB (las CryptoKey no extraíbles se guardan por structured clone) ----

const DB = "macbook-duo";
const STORE = "state";
const KEY = "pairing";

function db(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB, 1);
    req.onupgradeneeded = () => req.result.createObjectStore(STORE);
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function tx<T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const d = await db();
  return new Promise((resolve, reject) => {
    const r = fn(d.transaction(STORE, mode).objectStore(STORE));
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error);
  });
}

export const loadPairing = () => tx<Pairing | undefined>("readonly", (s) => s.get(KEY));
export async function savePairing(p: Pairing) {
  await tx("readwrite", (s) => s.put(p, KEY));
  await requestPersistence();
}

/** Pide a iOS que no borre IndexedDB por falta de espacio (si lo borra, hay que volver a emparejar).
 *  Se pide al guardar el emparejamiento y en cada arranque: es idempotente y barato. */
export async function requestPersistence(): Promise<boolean> {
  try {
    if (!navigator.storage?.persist) return false;
    return (await navigator.storage.persisted()) || (await navigator.storage.persist());
  } catch {
    return false;
  }
}
export const clearPairing = () => tx("readwrite", (s) => s.delete(KEY));
