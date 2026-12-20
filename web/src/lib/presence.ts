// ¿Qué computadores están prendidos? GET /status del Worker, firmado con la clave de cada computador
// ("macId|status|ts": sirve para preguntar, no para conectarse). No abre sesión ni desplaza a otro teléfono.
import { signalKey, signalSignature } from "./crypto";
import type { Pairing } from "./pairing";

/** online: listo · busy: otro teléfono lo está usando · offline: Tinybook no está abierto · unknown: sin respuesta. */
export type HostStatus = "online" | "busy" | "offline" | "unknown";

export async function hostStatus(p: Pairing): Promise<HostStatus> {
  try {
    const ts = Math.floor(Date.now() / 1000);
    const sig = await signalSignature(await signalKey(p.roomSecret), p.macId, "status", ts);
    const r = await fetch(`/status?${new URLSearchParams({ mac: p.macId, ts: String(ts), sig })}`, { cache: "no-store" });
    if (r.status === 404) return "offline"; // el computador nunca se registró en este servidor
    if (!r.ok) return "unknown";
    const j = (await r.json()) as { host: boolean; viewer: boolean };
    return !j.host ? "offline" : j.viewer ? "busy" : "online";
  } catch {
    return "unknown";
  }
}
