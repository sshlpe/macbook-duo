// MacBook Duo · Worker: sirve la PWA y la señalización.
//
// /signal?role=host|viewer&mac=<macId>&ts=<unix>&sig=<HMAC(signalKey, "macId|role|ts")>
//   signalKey = HKDF-SHA256(roomSecret, info = SIGNAL_HKDF_INFO). El DO nunca ve roomSecret: aprende
//   signalKey la primera vez que se registra el host (TOFU, cabecera X-Duo-Signal-Key) y después
//   solo verifica firmas. Ver docs/seguridad.md.
//
// Límites contra abuso (docs/seguridad.md § Límites): la señalización real son unas decenas de mensajes chicos por
// conexión. Todo lo que pase de eso se corta, para que nadie use el Worker como túnel de datos ni lo inunde.

import { DurableObject } from "cloudflare:workers";
import { SIGNAL_SKEW_S, SIGNAL_TYPES, type Turn } from "./protocol.gen";
import {
  type Credential, type TurnEnv, generateCredential, monthEgressBytes, monthlyCapBytes, revokeCredential,
  STUN_ONLY, turnConfigured,
} from "./turn";

interface Env extends TurnEnv {
  ROOM: DurableObjectNamespace<Room>;
  ASSETS: Fetcher;
  /** Rate Limiting de Workers (wrangler.jsonc). Opcionales: sin ellos (otro despliegue, tests) no se aplican. */
  SIGNAL_PER_IP?: RateLimit;
  NEW_ROOM_PER_IP?: RateLimit;
  /** Código de invitación (secreto: wrangler secret put INVITE_CODE). Con él, registrar un computador nuevo lo exige
   *  (cabecera X-Duo-Invite); los ya registrados no cambian. Sin él, cualquiera con la URL puede registrar uno. */
  INVITE_CODE?: string;
}

/** Mayúsculas, sin espacios ni guiones: "abcd-efgh" = "ABCD EFGH". */
function normalizeInvite(s: string): string {
  return s.toUpperCase().replace(/[^A-Z0-9]/g, "");
}

/** ¿Este registro trae el código correcto? Sin INVITE_CODE configurado, siempre sí. Comparación en tiempo constante. */
async function inviteOk(env: Env, offered: string | null): Promise<boolean> {
  const want = normalizeInvite(env.INVITE_CODE ?? "");
  if (!want) return true;
  const enc = new TextEncoder();
  const [a, b] = await Promise.all([
    crypto.subtle.digest("SHA-256", enc.encode(want)),
    crypto.subtle.digest("SHA-256", enc.encode(normalizeInvite(offered ?? ""))),
  ]);
  return crypto.subtle.timingSafeEqual(a, b);
}

type Role = "host" | "viewer";

/** Tamaño máximo por tipo de mensaje. Un SDP con audio y video ronda los 5 KB; un candidato ICE, 300 B. */
const MAX_BY_TYPE: Record<string, number> = { sdp: 16 * 1024, ice: 2 * 1024, join: 1024, bye: 1024 };
const MAX_MESSAGE = 16 * 1024;
/** Por socket y por minuto. Una conexión completa (join + SDP + ~20 ICE) son ~25 mensajes y ~15 KB. */
const MSGS_PER_MIN = 200;
const BYTES_PER_MIN = 512 * 1024;
/** Conexiones nuevas a una sala por minuto (las dos puntas juntas). La PWA reconecta, con suerte, cada pocos segundos. */
const CONNECTS_PER_MIN = 30;
/** Tras pasarse del límite, ese rol queda fuera de la sala por este tiempo. */
const PENALTY_MS = 60_000;
const CLOSE_RATE = 4008;
// presence y turn los emite solo el DO: un cliente no puede hacérselos llegar al otro.
const FORWARDED = new Set<string>(SIGNAL_TYPES.filter((t) => t !== "presence" && t !== "turn"));
/** Credenciales TURN: duran 4 h y se reutilizan mientras les quede más de 1 h (cada reconexión no pide una nueva). */
const TURN_TTL_S = 4 * 3600;
const TURN_REUSE_MIN_MS = 3600_000;
/** El uso del mes se vuelve a consultar como mucho cada 10 min; con credenciales vivas, se revisa cada 15 min. */
const USAGE_FRESH_MS = 10 * 60_000;
const USAGE_CHECK_MS = 15 * 60_000;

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
    if (url.pathname === "/invite") return checkInvite(req, env);
    if (url.pathname === "/status") return status(req, env, url);
    if (url.pathname.startsWith("/descargar/")) return download(url.pathname.slice("/descargar/".length));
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

    // Por IP, antes de tocar el Durable Object: corta scripts que abren conexiones en bucle.
    const ip = req.headers.get("CF-Connecting-IP") ?? "local";
    if (env.SIGNAL_PER_IP && !(await env.SIGNAL_PER_IP.limit({ key: ip })).success) {
      return text(429, "demasiadas conexiones; espera un minuto");
    }
    return env.ROOM.get(env.ROOM.idFromName(mac)).fetch(req);
  },
} satisfies ExportedHandler<Env>;

// ---------- Descargas: /descargar/windows, /descargar/mac (redirigen al instalador más nuevo) y /descargar/info ----------
// Releases separados por plataforma (host-win/README.md): Windows publica "win-v<versión>" con Tinybook.exe; el Mac
// "v<versión>" o "mac-v<versión>" con un .dmg. Así el link que se comparte no cambia al publicar una versión nueva.

const REPO = "sshlpe/macbook-duo";
const RELEASES_PAGE = `https://github.com/${REPO}/releases`;
const RELEASES_TTL_S = 300;

interface Installer { version: string; url: string; size: number; page: string }

function newerVersion(a: string, b: string): boolean {
  const pa = a.split(".").map((x) => parseInt(x) || 0), pb = b.split(".").map((x) => parseInt(x) || 0);
  for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
    if ((pa[i] ?? 0) !== (pb[i] ?? 0)) return (pa[i] ?? 0) > (pb[i] ?? 0);
  }
  return false;
}

/** Los instaladores más nuevos de cada plataforma. Cacheado 5 min (la API de GitHub sin token permite 60/h por IP). */
async function installers(): Promise<Partial<Record<"windows" | "mac", Installer>>> {
  const api = `https://api.github.com/repos/${REPO}/releases?per_page=30`;
  const resp = await fetch(api, {
    headers: { "User-Agent": "tinybook-worker", Accept: "application/vnd.github+json" },
    cf: { cacheTtl: RELEASES_TTL_S, cacheEverything: true },
  });
  if (!resp.ok) throw new Error(`GitHub ${resp.status}`);
  type Asset = { name: string; browser_download_url: string; size: number };
  const list = (await resp.json()) as { tag_name: string; draft: boolean; prerelease: boolean; html_url: string; assets: Asset[] }[];
  const out: Partial<Record<"windows" | "mac", Installer>> = {};
  for (const r of list) {
    if (r.draft || r.prerelease) continue;
    const win = /^win-v(\d[\d.]*)$/.exec(r.tag_name), mac = /^(?:mac-)?v(\d[\d.]*)$/.exec(r.tag_name);
    const platform = win ? "windows" : mac ? "mac" : null;
    const version = (win ?? mac)?.[1];
    const asset = r.assets.find((a) => (win ? a.name === "Tinybook.exe" : a.name.endsWith(".dmg")));
    if (!platform || !version || !asset) continue;
    const cur = out[platform];
    if (!cur || newerVersion(version, cur.version)) {
      out[platform] = { version, url: asset.browser_download_url, size: asset.size, page: r.html_url };
    }
  }
  return out;
}

async function download(what: string): Promise<Response> {
  if (what !== "windows" && what !== "mac" && what !== "info") return text(404, "no existe");
  let found: Awaited<ReturnType<typeof installers>> = {};
  try { found = await installers(); } catch (e) { console.log(`descargas: ${e}`); }
  if (what === "info") {
    return new Response(JSON.stringify(found), {
      // Sin cache en el navegador: al publicar una versión, la página la muestra apenas vence el cache de arriba.
      headers: { "content-type": "application/json", "cache-control": "no-store" },
    });
  }
  // Sin release (o GitHub caído): a la página de releases, que siempre sirve.
  return Response.redirect(found[what]?.url ?? RELEASES_PAGE, 302);
}

/** GET /status?mac&ts&sig: ¿el computador está conectado al servidor? Para la lista de computadores de la PWA.
 *  Sin abrir un WebSocket (abrirlo desplazaría al teléfono que lo esté usando). Firma propia, "macId|status|ts":
 *  sirve para preguntar, no para conectarse como viewer. */
async function status(req: Request, env: Env, url: URL): Promise<Response> {
  const p = url.searchParams;
  const mac = p.get("mac") ?? "", ts = Number(p.get("ts")), sig = p.get("sig") ?? "";
  if (!MAC_RE.test(mac) || !Number.isInteger(ts) || !B64URL_RE.test(sig) || sig.length > 64) return text(400, "parámetros inválidos");
  if (Math.abs(Date.now() / 1000 - ts) > SIGNAL_SKEW_S) return text(401, "hora fuera de rango");
  const ip = req.headers.get("CF-Connecting-IP") ?? "local";
  if (env.SIGNAL_PER_IP && !(await env.SIGNAL_PER_IP.limit({ key: ip })).success) return text(429, "demasiadas consultas");
  return env.ROOM.get(env.ROOM.idFromName(mac)).fetch(new Request(`https://room/status?${p}`));
}

/** POST /invite (cabecera X-Duo-Invite): para que la app compruebe el código al configurarse, antes de registrarse.
 *  { required, ok }. Comparte el límite de registros nuevos por IP: no sirve para adivinar el código más rápido. */
async function checkInvite(req: Request, env: Env): Promise<Response> {
  if (req.method !== "POST") return text(405, "usa POST");
  const required = normalizeInvite(env.INVITE_CODE ?? "") !== "";
  const ip = req.headers.get("CF-Connecting-IP") ?? "local";
  if (required && env.NEW_ROOM_PER_IP && !(await env.NEW_ROOM_PER_IP.limit({ key: ip })).success) {
    return text(429, "demasiados intentos; espera un minuto");
  }
  const ok = await inviteOk(env, req.headers.get("X-Duo-Invite"));
  return new Response(JSON.stringify({ required, ok }), {
    headers: { "content-type": "application/json", "cache-control": "no-store" },
  });
}

/** Contadores en memoria: se pierden al hibernar, y está bien, porque un DO hibernado no está gastando. */
interface Usage { windowStart: number; msgs: number; bytes: number }
interface MonthUsage { month: string; bytes: number; at: number }

export class Room extends DurableObject<Env> {
  private usage = new Map<WebSocket, Usage>();
  private connects: number[] = [];
  private penaltyUntil: Partial<Record<Role, number>> = {};

  async fetch(req: Request): Promise<Response> {
    if (new URL(req.url).pathname === "/status") return this.status(req);
    const p = new URL(req.url).searchParams;
    const role = p.get("role") as Role;
    const now = Date.now();
    if ((this.penaltyUntil[role] ?? 0) > now) return text(429, "límite de mensajes superado; espera un minuto");
    this.connects = this.connects.filter((t) => now - t < 60_000);
    if (this.connects.length >= CONNECTS_PER_MIN) return text(429, "demasiadas conexiones a este Mac; espera un minuto");
    this.connects.push(now);

    const mac = p.get("mac")!;
    const ts = p.get("ts")!;
    const sig = p.get("sig")!;
    const offered = req.headers.get("X-Duo-Signal-Key");

    const stored = await this.ctx.storage.get<string>("signalKey");
    let key = stored;
    if (!stored) {
      // Primer registro: solo el host puede fijar la clave.
      if (role !== "host" || !offered || !B64URL_RE.test(offered)) return text(404, "Mac desconocido");
      // Salas nuevas por IP: registrar un Mac es una vez por instalación, no algo que se repita.
      const ip = req.headers.get("CF-Connecting-IP") ?? "local";
      if (this.env.NEW_ROOM_PER_IP && !(await this.env.NEW_ROOM_PER_IP.limit({ key: ip })).success) {
        return text(429, "demasiados Macs nuevos desde esta red; espera un minuto");
      }
      // Después del límite: cada intento con un código equivocado gasta uno de los registros del minuto.
      if (!(await inviteOk(this.env, req.headers.get("X-Duo-Invite")))) return text(403, "código de invitación inválido");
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
    server.serializeAttachment({ mac }); // sobrevive a la hibernación: el macId etiqueta el uso de TURN
    this.broadcastPresence();
    return new Response(null, { status: 101, webSocket: client });
  }

  async webSocketMessage(ws: WebSocket, msg: string | ArrayBuffer) {
    const role = this.ctx.getTags(ws)[0] as Role;
    const size = typeof msg === "string" ? msg.length : msg.byteLength;
    if (!this.withinBudget(ws, role, size)) return;

    if (typeof msg !== "string" || msg.length > MAX_MESSAGE) return;
    let t: unknown;
    try { t = JSON.parse(msg)?.t; } catch { return; }
    if (typeof t !== "string" || !FORWARDED.has(t) || msg.length > (MAX_BY_TYPE[t] ?? MAX_MESSAGE)) return;

    // Antes de pedir la oferta, los dos reciben los servidores ICE (con TURN si queda cupo este mes).
    if (t === "join" && role === "viewer" && turnConfigured(this.env)) {
      const mac = (ws.deserializeAttachment() as { mac?: string } | null)?.mac;
      if (mac) {
        const turn = JSON.stringify(await this.turnFor(mac));
        for (const s of [...this.open("host"), ...this.open("viewer")]) { try { s.send(turn); } catch {} }
      }
    }

    const target: Role = role === "host" ? "viewer" : "host";
    for (const other of this.open(target)) {
      try { other.send(msg); } catch {}
    }
  }

  /** Cuenta todo lo que entra (también lo que luego se descarta). Al pasarse: cierra y deja fuera a ese rol un rato. */
  private withinBudget(ws: WebSocket, role: Role, size: number): boolean {
    const now = Date.now();
    // Mientras dura la penalización no hay sockets legítimos de ese rol (se rechazan con 429): lo que llegue
    // es lo que el socket cortado ya tenía en camino.
    if ((this.penaltyUntil[role] ?? 0) > now) return false;
    let u = this.usage.get(ws);
    if (!u || now - u.windowStart >= 60_000) { u = { windowStart: now, msgs: 0, bytes: 0 }; this.usage.set(ws, u); }
    u.msgs++; u.bytes += size;
    if (u.msgs <= MSGS_PER_MIN && u.bytes <= BYTES_PER_MIN) return true;
    this.penaltyUntil[role] = now + PENALTY_MS;
    this.usage.delete(ws);
    console.log(`límite superado (${role}: ${u.msgs} mensajes, ${u.bytes} B en el minuto)`);
    try {
      ws.send(JSON.stringify({ t: "bye", reason: "rate-limited" }));
      ws.close(CLOSE_RATE, "límite de mensajes");
    } catch {}
    this.broadcastPresence(ws);
    return false;
  }

  async webSocketClose(ws: WebSocket, code: number) {
    this.usage.delete(ws);
    try { ws.close(code === 1005 ? 1000 : code, "cerrado"); } catch {}
    this.broadcastPresence(ws);
  }

  async webSocketError(ws: WebSocket) {
    this.usage.delete(ws);
    this.broadcastPresence(ws);
  }

  // ---------- TURN con tope mensual ----------

  private async turnFor(mac: string): Promise<Turn> {
    let bytes: number;
    try { bytes = await this.monthUsage(mac); } catch (e) {
      console.log(`TURN: no se pudo leer el uso (${(e as Error).message}); solo STUN`);
      return { t: "turn", iceServers: STUN_ONLY, relay: false, reason: "usage-unavailable" };
    }
    if (bytes >= monthlyCapBytes(this.env)) return { t: "turn", iceServers: STUN_ONLY, relay: false, reason: "quota" };

    let cred = await this.ctx.storage.get<Credential>("turnCred");
    if (!cred || cred.expires - Date.now() < TURN_REUSE_MIN_MS) {
      try { cred = await generateCredential(this.env, mac, TURN_TTL_S); } catch (e) {
        console.log(`TURN: ${(e as Error).message}; solo STUN`);
        return { t: "turn", iceServers: STUN_ONLY, relay: false, reason: "error" };
      }
      const issued = (await this.ctx.storage.get<{ username: string; expires: number }[]>("turnIssued")) ?? [];
      issued.push({ username: cred.username, expires: cred.expires });
      await this.ctx.storage.put({ turnCred: cred, turnIssued: issued.filter((c) => c.expires > Date.now()), turnMac: mac });
    }
    if (!(await this.ctx.storage.getAlarm())) await this.ctx.storage.setAlarm(Date.now() + USAGE_CHECK_MS);
    return { t: "turn", iceServers: cred.iceServers, relay: true };
  }

  private async monthUsage(mac: string, force = false): Promise<number> {
    const month = new Date().toISOString().slice(0, 7);
    const cached = await this.ctx.storage.get<MonthUsage>("turnUsage");
    if (!force && cached && cached.month === month && Date.now() - cached.at < USAGE_FRESH_MS) return cached.bytes;
    const bytes = await monthEgressBytes(this.env, mac);
    await this.ctx.storage.put("turnUsage", { month, bytes, at: Date.now() } satisfies MonthUsage);
    return bytes;
  }

  /** Mientras haya credenciales vivas: si el Mac pasó el tope, se revocan (la sesión por relevo se corta). */
  async alarm() {
    const issued = ((await this.ctx.storage.get<{ username: string; expires: number }[]>("turnIssued")) ?? [])
      .filter((c) => c.expires > Date.now());
    const mac = await this.ctx.storage.get<string>("turnMac");
    if (!issued.length || !mac || !turnConfigured(this.env)) { await this.ctx.storage.delete(["turnIssued", "turnCred"]); return; }

    let bytes: number | null = null;
    try { bytes = await this.monthUsage(mac, true); } catch (e) { console.log(`TURN: revisión de uso falló (${(e as Error).message})`); }
    if (bytes !== null && bytes >= monthlyCapBytes(this.env)) {
      console.log(`TURN: ${mac.slice(0, 8)}… llegó al tope (${(bytes / 1e9).toFixed(2)} GB); revocando ${issued.length}`);
      await Promise.allSettled(issued.map((c) => revokeCredential(this.env, c.username)));
      await this.ctx.storage.delete(["turnIssued", "turnCred"]);
      const turn = JSON.stringify({ t: "turn", iceServers: STUN_ONLY, relay: false, reason: "quota" } satisfies Turn);
      for (const s of [...this.open("host"), ...this.open("viewer")]) { try { s.send(turn); } catch {} }
      return;
    }
    await this.ctx.storage.put("turnIssued", issued);
    await this.ctx.storage.setAlarm(Date.now() + USAGE_CHECK_MS);
  }

  private async status(req: Request): Promise<Response> {
    const p = new URL(req.url).searchParams;
    const key = await this.ctx.storage.get<string>("signalKey");
    if (!key) return text(404, "Mac desconocido");
    if (!(await verifySig(key, `${p.get("mac")}|status|${p.get("ts")}`, p.get("sig")!))) return text(401, "firma inválida");
    return new Response(JSON.stringify({ host: this.open("host").length > 0, viewer: this.open("viewer").length > 0 }), {
      headers: { "content-type": "application/json", "cache-control": "no-store" },
    });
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
