// Prueba de la señalización contra `wrangler dev` (por defecto) o una URL: node test/signal.test.mjs [baseURL]
// Cubre: TOFU del host, firma, ventana de tiempo, viewer sin host, reenvío, presencia y desplazamiento.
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
    ws.on("open", () => resolve({ ok: true, ws, inbox }));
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

const hostHeaders = { "X-Duo-Signal-Key": b64url(signalKey) };

let r = await open(url("viewer"));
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

const viewer = await open(url("viewer"));
check("viewer con firma válida", viewer.ok);
await wait(300);
check("presencia host+viewer llega al host", host.inbox.some((m) => m.t === "presence" && m.host && m.viewer));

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

host.ws.close();
await wait(200);
console.log(failures ? `\n${failures} fallo(s)` : "\nTodo OK");
process.exit(failures ? 1 : 0);
