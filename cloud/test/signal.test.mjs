// Prueba de la señalización contra `wrangler dev` (por defecto) o una URL: node test/signal.test.mjs [baseURL]
// Cubre: TOFU del host, firma, ventana de tiempo, viewer sin host, reenvío, presencia, desplazamiento y límites.
import { createHmac, hkdfSync, randomBytes } from "node:crypto";
import WebSocket from "ws";

const base = (process.argv[2] ?? "http://127.0.0.1:8787").replace(/^http/, "ws");
const b64url = (buf) => Buffer.from(buf).toString("base64url");

const macId = randomBytes(16).toString("hex");
const roomSecret = randomBytes(32);
const signalKey = Buffer.from(hkdfSync("sha256", roomSecret, Buffer.alloc(0), "duo-signal-v1", 32));

function url(role, { key = signalKey, ts = Math.floor(Date.now() / 1000) } = {}) {
  const sig = createHmac("sha256", key).update(`${macId}|${role}|${ts}`).digest("base64url");
  return `${base}/signal?role=${role}&mac=${macId}&ts=${ts}&sig=${sig}`;
}

function open(u, headers = {}) {
  return new Promise((resolve) => {
    const ws = new WebSocket(u, { headers });
    const inbox = [];
    ws.on("message", (d) => inbox.push(JSON.parse(d.toString())));
    const r = { ok: true, ws, inbox, closeCode: null };
    ws.on("close", (code) => { r.closeCode = code; });
    ws.on("open", () => resolve(r));
    ws.on("unexpected-response", (_, res) => resolve({ ok: false, status: res.statusCode }));
    ws.on("error", () => resolve({ ok: false, status: "error" }));
  });
}
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
let failures = 0;
function check(name, cond, extra = "") {
  console.log(`${cond ? "✓" : "✗"} ${name}${extra ? ` (${extra})` : ""}`);
  if (!cond) failures++;
}

let r;
// Con DUO_INVITE (el INVITE_CODE con que corre el Worker), se prueba también el código de invitación.
const invite = process.env.DUO_INVITE;
const hostHeaders = { "X-Duo-Signal-Key": b64url(signalKey), ...(invite ? { "X-Duo-Invite": invite } : {}) };

if (invite) {
  const httpBase = base.replace(/^ws/, "http");
  const inv = async (code) => (await fetch(`${httpBase}/invite`, { method: "POST", headers: code ? { "X-Duo-Invite": code } : {} })).json();
  let j = await inv("otro-codigo");
  check("/invite con código equivocado → ok false", j.required === true && j.ok === false, JSON.stringify(j));
  j = await inv(` ${invite.toLowerCase().replace(/(.{4})/, "$1-")} `);
  check("/invite ignora mayúsculas, espacios y guiones", j.ok === true, JSON.stringify(j));
  r = await open(url("host"), { "X-Duo-Signal-Key": b64url(signalKey) });
  check("registro nuevo sin código → 403", !r.ok && r.status === 403, r.status);
  await wait(61_000); // el límite de registros nuevos por IP (5/min) ya se gastó en parte
}

r = await open(url("viewer"));
check("viewer antes de que exista el Mac → 404", !r.ok && r.status === 404, r.status);

r = await open(url("host"));
check("host sin clave la primera vez → 404", !r.ok && r.status === 404, r.status);

r = await open(url("host", { key: randomBytes(32) }), hostHeaders);
check("host con firma de otra clave → 401", !r.ok && r.status === 401, r.status);

r = await open(url("host", { ts: Math.floor(Date.now() / 1000) - 600 }), hostHeaders);
check("firma vieja (10 min) → 401", !r.ok && r.status === 401, r.status);

const host = await open(url("host"), hostHeaders);
check("host registra la clave (TOFU)", host.ok);

r = await open(url("host"), { "X-Duo-Signal-Key": b64url(randomBytes(32)) });
check("host con otra clave después del registro → 409", !r.ok && r.status === 409, r.status);

const statusUrl = (role = "status", key = signalKey) => {
  const ts = Math.floor(Date.now() / 1000);
  const sig = createHmac("sha256", key).update(`${macId}|${role}|${ts}`).digest("base64url");
  return `${base.replace(/^ws/, "http")}/status?mac=${macId}&ts=${ts}&sig=${sig}`;
};
let st = await fetch(statusUrl());
let sj = st.ok ? await st.json() : null;
check("/status con el host conectado → host true, viewer false", sj?.host === true && sj?.viewer === false, JSON.stringify(sj));
st = await fetch(statusUrl("viewer"));
check("/status con firma de viewer (no de status) → 401", st.status === 401, st.status);
st = await fetch(statusUrl("status", randomBytes(32)));
check("/status con otra clave → 401", st.status === 401, st.status);

const viewer = await open(url("viewer"));
check("viewer con firma válida", viewer.ok);
await wait(300);
check("presencia host+viewer llega al host", host.inbox.some((m) => m.t === "presence" && m.host && m.viewer));
sj = await (await fetch(statusUrl())).json();
check("/status no desplaza al viewer y lo ve conectado", sj.viewer === true && viewer.closeCode === null, JSON.stringify(sj));

viewer.ws.send(JSON.stringify({ t: "join", viewerId: "v1" }));
viewer.ws.send(JSON.stringify({ t: "presence", host: false, viewer: false }));
viewer.ws.send(JSON.stringify({ t: "otro", x: 1 }));
host.ws.send(JSON.stringify({ t: "sdp", sdp: { type: "offer", sdp: "v=0" } }));
await wait(400);
check("join reenviado al host", host.inbox.some((m) => m.t === "join" && m.viewerId === "v1"));
check("presence falsa del viewer no se reenvía", !host.inbox.some((m) => m.t === "presence" && !m.host));
check("tipo desconocido no se reenvía", !host.inbox.some((m) => m.t === "otro"));
check("sdp reenviado al viewer", viewer.inbox.some((m) => m.t === "sdp" && m.sdp.type === "offer"));

const viewer2 = await open(url("viewer"));
await wait(400);
check("segundo viewer desplaza al primero (bye)", viewer2.ok && viewer.inbox.some((m) => m.t === "bye" && m.reason === "replaced"));

viewer2.ws.close();
await wait(500);
check("al cerrar el viewer, presencia viewer=false", host.inbox.at(-1)?.t === "presence" && host.inbox.at(-1).viewer === false, JSON.stringify(host.inbox.at(-1)));

// Tamaño por tipo: un "sdp" de 20 KB no se reenvía (el máximo es 16 KB).
const v3 = await open(url("viewer"));
await wait(300);
const before = host.inbox.length;
v3.ws.send(JSON.stringify({ t: "sdp", sdp: { type: "answer", sdp: "x".repeat(20 * 1024) } }));
v3.ws.send(JSON.stringify({ t: "ice", candidate: "y".repeat(3 * 1024) }));
await wait(400);
check("sdp/ice más grandes que su máximo no se reenvían", !host.inbox.slice(before).some((m) => m.t === "sdp" || m.t === "ice"));

// Ritmo: 250 mensajes en un segundo superan los 200/min → bye rate-limited, cierre 4008 y 429 al reconectar.
for (let i = 0; i < 250; i++) v3.ws.send(JSON.stringify({ t: "ice", candidate: { candidate: `c${i}` } }));
await wait(800);
check("inundación del viewer → bye rate-limited", v3.inbox.some((m) => m.t === "bye" && m.reason === "rate-limited"));
check("… y cierre 4008", v3.closeCode === 4008, v3.closeCode);
const relayed = host.inbox.filter((m) => m.t === "ice").length;
check("… y solo pasan los primeros ~200", relayed <= 200, relayed);
r = await open(url("viewer"));
check("el viewer queda fuera un minuto → 429", !r.ok && r.status === 429, r.status);
check("el host sigue conectado", host.ws.readyState === WebSocket.OPEN);

host.ws.close();
await wait(200);
console.log(failures ? `\n${failures} fallo(s)` : "\nTodo OK");
process.exit(failures ? 1 : 0);
