// MacBook Duo · Worker: sirve la PWA y la señalización.
//
// /signal?role=host|viewer&mac=<macId>&ts=<unix>&sig=<HMAC(signalKey, "macId|role|ts")>
//   signalKey = HKDF-SHA256(roomSecret, info = SIGNAL_HKDF_INFO). El DO nunca ve roomSecret: aprende
//   signalKey la primera vez que se registra el host (TOFU, cabecera X-Duo-Signal-Key) y después
//   solo verifica firmas. Ver docs/seguridad.md.

import { DurableObject } from "cloudflare:workers";
import { SIGNAL_SKEW_S, SIGNAL_TYPES } from "./protocol.gen";

interface Env {
  ROOM: DurableObjectNamespace<Room>;
  ASSETS: Fetcher;
}

type Role = "host" | "viewer";
const MAX_MESSAGE = 64 * 1024;
const FORWARDED = new Set<string>(SIGNAL_TYPES.filter((t) => t !== "presence"));

const MAC_RE = /^[0-9a-f]{32}$/;
const B64URL_RE = /^[A-Za-z0-9_-]+$/;

function b64urlDecode(s: string): Uint8Array {
  const pad = s.length % 4 === 0 ? "" : "=".repeat(4 - (s.length % 4));
  const bin = atob(s.replace(/-/g, "+").replace(/_/g, "/") + pad);
  return Uint8Array.from(bin, (c) => c.charCodeAt(0));
}

function text(status: number, body: string): Response {
  return new Response(body, { status, headers: { "content-type": "text/plain; charset=utf-8" } });
}

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    const url = new URL(req.url);
    if (url.pathname !== "/signal") return env.ASSETS.fetch(req);

    const p = url.searchParams;
    const role = p.get("role");
    const mac = p.get("mac") ?? "";
    const ts = Number(p.get("ts"));
    const sig = p.get("sig") ?? "";
    if ((role !== "host" && role !== "viewer") || !MAC_RE.test(mac) || !Number.isInteger(ts)
        || !B64URL_RE.test(sig) || sig.length > 64) {
      return text(400, "parámetros inválidos");
    }
    if (Math.abs(Date.now() / 1000 - ts) > SIGNAL_SKEW_S) return text(401, "hora fuera de rango");
    if (req.headers.get("Upgrade")?.toLowerCase() !== "websocket") return text(426, "se esperaba WebSocket");

    return env.ROOM.get(env.ROOM.idFromName(mac)).fetch(req);
  },
} satisfies ExportedHandler<Env>;

export class Room extends DurableObject<Env> {
  async fetch(req: Request): Promise<Response> {
    const p = new URL(req.url).searchParams;
    const role = p.get("role") as Role;
    const mac = p.get("mac")!;
    const ts = p.get("ts")!;
    const sig = p.get("sig")!;
    const offered = req.headers.get("X-Duo-Signal-Key");

    const stored = await this.ctx.storage.get<string>("signalKey");
    let key = stored;
    if (!stored) {
      // Primer registro: solo el host puede fijar la clave.
      if (role !== "host" || !offered || !B64URL_RE.test(offered)) return text(404, "Mac desconocido");
      key = offered;
    } else if (role === "host" && offered && offered !== stored) {
      return text(409, "este Mac ya tiene otra clave; regenera el Mac (macId nuevo)");
    }

    if (!(await verifySig(key!, `${mac}|${role}|${ts}`, sig))) return text(401, "firma inválida");
    if (!stored) await this.ctx.storage.put("signalKey", key);

    // Un socket por rol: el nuevo desplaza al anterior, que recibe bye.
    for (const old of this.ctx.getWebSockets(role)) {
      try {
        old.send(JSON.stringify({ t: "bye", reason: "replaced" }));
        old.close(4001, "reemplazado");
      } catch {}
    }

    const [client, server] = Object.values(new WebSocketPair());
    this.ctx.acceptWebSocket(server, [role]);
    this.broadcastPresence();
    return new Response(null, { status: 101, webSocket: client });
  }

  async webSocketMessage(ws: WebSocket, msg: string | ArrayBuffer) {
    if (typeof msg !== "string" || msg.length > MAX_MESSAGE) return;
    let t: unknown;
    try { t = JSON.parse(msg)?.t; } catch { return; }
    if (typeof t !== "string" || !FORWARDED.has(t)) return;

    const role = this.ctx.getTags(ws)[0] as Role;
    const target: Role = role === "host" ? "viewer" : "host";
    for (const other of this.open(target)) {
      try { other.send(msg); } catch {}
    }
  }

  async webSocketClose(ws: WebSocket, code: number) {
    try { ws.close(code === 1005 ? 1000 : code, "cerrado"); } catch {}
    this.broadcastPresence(ws);
  }

  async webSocketError(ws: WebSocket) {
    this.broadcastPresence(ws);
  }

  private open(role: Role, except?: WebSocket): WebSocket[] {
    return this.ctx.getWebSockets(role).filter((s) => s !== except && s.readyState === WebSocket.READY_STATE_OPEN);
  }

  private broadcastPresence(except?: WebSocket) {
    const msg = JSON.stringify({ t: "presence", host: this.open("host", except).length > 0, viewer: this.open("viewer", except).length > 0 });
    for (const s of [...this.open("host", except), ...this.open("viewer", except)]) {
      try { s.send(msg); } catch {}
    }
  }
}

async function verifySig(keyB64: string, message: string, sigB64: string): Promise<boolean> {
  try {
    const key = await crypto.subtle.importKey("raw", b64urlDecode(keyB64), { name: "HMAC", hash: "SHA-256" }, false, ["verify"]);
    return await crypto.subtle.verify("HMAC", key, b64urlDecode(sigB64), new TextEncoder().encode(message));
  } catch {
    return false;
  }
}
