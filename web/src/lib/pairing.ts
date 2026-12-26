// Emparejamiento: el enlace del QR y su almacenamiento en IndexedDB.
//
// El enlace es https://<origen>/#pair=<base64url(JSON {v, m, s, c, n})>. Va en el fragmento para que
// nunca llegue al servidor. En iOS la app instalada no comparte almacenamiento con Safari, así que el
// QR se escanea desde dentro de la app (ver docs/seguridad.md).
import type { SavedPass } from "./unlockpass";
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
  /** Qué es el computador (de pair.ok.host). Sin él, un host anterior a la 0.2.0 (Mac). */
  platform?: "mac" | "windows";
  /** Nombre puesto en este teléfono; sin él, se muestra hostName. */
  alias?: string;
  /** Teclado para un PC con Windows (sin él, el de Windows). */
  keyboard?: "mac" | "windows";
  /** Contraseña guardada para desbloquearlo al entrar (lib/unlockpass.ts). */
  pass?: SavedPass;
  /** Se eligió no volver a preguntar si guardarla. */
  noPass?: boolean;
  /** Última vez que se eligió. */
  usedAt?: number;
  /** Cuándo se emparejó: el orden de la lista, que así no cambia con el uso. */
  pairedAt?: number;
}

export const displayName = (p: Pairing) => p.alias || p.hostName;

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

/** Cómo aparece este teléfono en la lista de dispositivos del computador. */
function defaultDeviceName(): string {
  const ua = navigator.userAgent;
  if (/Android/.test(ua)) return "Teléfono Android";
  if (/iPad/.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1)) return "iPad";
  if (/iPhone/.test(ua)) return "iPhone";
  return "Navegador";
}

export async function createPairing(link: PairingLink, deviceName = defaultDeviceName()): Promise<Pairing> {
  const keys = await generateDeviceKey();
  // Volver a emparejar el mismo computador conserva su nombre y su teclado.
  const old = (await listPairings()).find((p) => p.macId === link.macId);
  const pairing: Pairing = {
    alias: old?.alias,
    keyboard: old?.keyboard,
    pairedAt: old?.pairedAt ?? Date.now(),
    macId: link.macId,
    roomSecret: link.roomSecret,
    hostName: link.hostName,
    deviceId: crypto.randomUUID(),
    deviceName,
    keys,
    publicKey: await exportPublicKey(keys),
    pendingCode: link.code,
  };
  await selectPairing(pairing);
  return pairing;
}

// ---- IndexedDB (las CryptoKey no extraíbles se guardan por structured clone) ----
// Varios computadores: cada uno en "pairing:<macId>", con su propia clave de dispositivo. "current" es el que se
// abre al arrancar. Hasta la versión con un solo computador estaba todo en "pairing": se migra al leer.

const DB = "macbook-duo";
const STORE = "state";
const LEGACY_KEY = "pairing";
const PREFIX = "pairing:";
const CURRENT = "current";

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

async function migrate() {
  const old = await tx<Pairing | undefined>("readonly", (s) => s.get(LEGACY_KEY));
  if (!old) return;
  await tx("readwrite", (s) => s.put({ ...old, usedAt: old.usedAt ?? Date.now() }, PREFIX + old.macId));
  await tx("readwrite", (s) => s.put(old.macId, CURRENT));
  await tx("readwrite", (s) => s.delete(LEGACY_KEY));
}

/** Todos los computadores emparejados, en el orden en que se emparejaron. */
export async function listPairings(): Promise<Pairing[]> {
  await migrate();
  const all = await tx<Pairing[]>("readonly", (s) =>
    s.getAll(IDBKeyRange.bound(PREFIX, PREFIX + "\uffff")) as IDBRequest<Pairing[]>);
  // Los emparejados antes de que existiera pairedAt reciben un orden una sola vez: primero los Mac (los PC llegaron
  // después) y, entre iguales, el de uso más antiguo. Números chicos: quedan antes que cualquier fecha.
  const undated = all.filter((p) => p.pairedAt === undefined)
    .sort((a, b) => Number(a.platform === "windows") - Number(b.platform === "windows") || (a.usedAt ?? 0) - (b.usedAt ?? 0));
  if (undated.length) {
    const base = all.filter((p) => (p.pairedAt ?? Infinity) < 1e6).length;
    for (const [i, p] of undated.entries()) {
      p.pairedAt = base + i + 1;
      await tx("readwrite", (s) => s.put(p, PREFIX + p.macId));
    }
  }
  return all.sort((a, b) => a.pairedAt! - b.pairedAt!);
}

/** Guarda (o reemplaza: volver a emparejar el mismo computador) un emparejamiento. */
export async function savePairing(p: Pairing) {
  await tx("readwrite", (s) => s.put(p, PREFIX + p.macId));
  await requestPersistence();
}

/** Lo marca como el que se abre al arrancar. */
export async function selectPairing(p: Pairing) {
  p.usedAt = Date.now();
  await savePairing(p);
  await tx("readwrite", (s) => s.put(p.macId, CURRENT));
}

export const removePairing = (macId: string) => tx("readwrite", (s) => s.delete(PREFIX + macId));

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

