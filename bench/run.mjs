#!/usr/bin/env node
// Banco de pruebas de streaming: Safari de este Mac hace de teléfono, manejado por safaridriver, contra un host
// de desarrollo y el Worker local. Mide latencia de punta a punta (el mismo "Medir latencia" de la app) en
// reposo y justo después de una ráfaga (Mission Control), para cada transporte de video.
//
//   node bench/run.mjs [--transports webrtc,direct] [--reps 2] [--no-build]
//
// Requisitos (una vez): `sudo safaridriver --enable`. El certificado "MacBook Duo Dev" (host-mac/README.md).
// Mientras corre (~1–2 min por transporte) no uses el Mac: es como estar conectado desde el teléfono.
// Cierra la app instalada y la vuelve a abrir al terminar. Resultados en bench/results/.
import { spawn, execSync } from "node:child_process";
import { mkdirSync, mkdtempSync, writeFileSync, createWriteStream } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..");
const args = process.argv.slice(2);
const opt = (name, def) => { const i = args.indexOf(`--${name}`); return i >= 0 ? args[i + 1] : def; };
const TRANSPORTS = opt("transports", "webrtc,direct").split(",");
const REPS = Number(opt("reps", "2"));
const BUILD = !args.includes("--no-build");
const ZOOM = !args.includes("--no-zoom");
const PORT = 8787, WD = 4444;
const ORIGIN = `http://127.0.0.1:${PORT}`;
const APP = join(ROOT, "host-mac/build.noindex/MacBook Duo.app/Contents/MacOS/DuoHost");

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const log = (...a) => console.log(`[${new Date().toISOString().slice(11, 19)}]`, ...a);
const procs = [];
let session = null;

async function waitFor(what, fn, ms = 30000, every = 300) {
  const end = Date.now() + ms;
  for (;;) {
    try { const v = await fn(); if (v) return v; } catch {}
    if (Date.now() > end) throw new Error(`no llegó: ${what}`);
    await sleep(every);
  }
}

function start(name, cmd, argv, opts = {}) {
  // Grupo de procesos propio: wrangler (vía npx) lanza workerd, y hay que poder cerrar todo junto.
  const p = spawn(cmd, argv, { stdio: ["ignore", "pipe", "pipe"], detached: true, ...opts });
  procs.push(p);
  p.on("exit", (code) => { if (!p.stopping) log(`${name} terminó (${code})`); });
  return p;
}

// ---- WebDriver (safaridriver), sin dependencias ----
async function wd(method, path, body) {
  const r = await fetch(`http://127.0.0.1:${WD}${path}`, {
    method, headers: { "content-type": "application/json" }, body: body ? JSON.stringify(body) : undefined,
  });
  const j = await r.json();
  if (!r.ok) throw new Error(`webdriver ${path}: ${j.value?.message ?? r.status}`);
  return j.value;
}
const js = (script, ...a) => wd("POST", `/session/${session}/execute/sync`, { script, args: a });
const jsAsync = (script, ...a) => wd("POST", `/session/${session}/execute/async`, { script, args: a });

async function measure(label) {
  const r = await jsAsync(`const cb = arguments[arguments.length - 1];
    window.__duo.measure(arguments[0]).then((r) => cb(r), (e) => cb({ error: String(e && e.message || e) }));`, label);
  if (r.error) throw new Error(r.error);
  return r;
}

async function burst() {
  // Mission Control abrir/cerrar dos veces: la ráfaga que antes dejaba el video pegado.
  for (let i = 0; i < 2; i++) {
    await js(`window.__duo.shortcut(["ctrl", "ArrowUp"])`); await sleep(1500);
    await js(`window.__duo.shortcut(["ctrl", "ArrowUp"])`); await sleep(1200);
  }
}

async function main() {
  mkdirSync(join(ROOT, "bench/results"), { recursive: true });
  if (BUILD) {
    log("compilando web y host…");
    execSync("npm --prefix web run build", { cwd: ROOT, stdio: "ignore" });
    execSync("./scripts/bundle.sh", { cwd: join(ROOT, "host-mac"), stdio: "ignore" });
  }

  log("Worker local…");
  const wrangler = start("wrangler", "npx", ["wrangler", "dev", "--port", String(PORT), "--ip", "127.0.0.1"], { cwd: join(ROOT, "cloud") });
  await waitFor("Worker local", async () => (await fetch(ORIGIN)).ok, 60000, 500);

  log("cerrando la app instalada…");
  try { execSync(`osascript -e 'tell application id "dev.macbookduo.host" to quit'`, { stdio: "ignore" }); } catch {}
  await sleep(1500);

  log("host de desarrollo…");
  const store = mkdtempSync(join(tmpdir(), "duo-bench-"));
  const host = start("host", APP, [], {
    env: { ...process.env, DUO_STORE_DIR: store, DUO_SERVER: ORIGIN, DUO_DEV_PAIR: "1", DUO_EXCLUDE_APP: "com.apple.Safari" },
  });
  const hostLog = [];
  const stamp = new Date().toISOString().replace(/[:.]/g, "-").slice(0, 19);
  const hostFile = createWriteStream(join(ROOT, `bench/results/${stamp}-host.log`));
  let link = null;
  const onLine = (buf) => {
    for (const line of buf.toString().split("\n")) {
      if (!line) continue;
      hostLog.push(line);
      if (!line.includes("enlace de pairing")) hostFile.write(line + "\n"); // el enlace lleva el secreto: no se guarda
      const m = line.match(/enlace de pairing \(dev\): (\S+)/);
      if (m) link = m[1];
    }
  };
  host.stdout.on("data", onLine);
  host.stderr.on("data", onLine);
  await waitFor("enlace de pairing del host", () => link, 30000);

  log("Safari…");
  const driver = start("safaridriver", "safaridriver", ["-p", String(WD)]);
  await waitFor("safaridriver", async () => (await fetch(`http://127.0.0.1:${WD}/status`)).ok, 10000);
  const s = await wd("POST", "/session", { capabilities: { alwaysMatch: { browserName: "safari" } } });
  session = s.sessionId;
  await wd("POST", `/session/${session}/window/rect`, { x: 0, y: 0, width: 1100, height: 720 });
  await wd("POST", `/session/${session}/url`, { url: link.replace(/^[^#]+/, `${ORIGIN}/?bench`) });
  await waitFor("conexión y primer cuadro", async () => {
    const st = await js(`return window.__duo ? window.__duo.state() : null`);
    return st && st.phase === "connected" && st.frameW > 0 && st.displayW > 0 && st;
  }, 45000, 500);
  log("conectado");
  await sleep(4000); // que se asiente la pantalla virtual

  const results = [];
  for (const t of TRANSPORTS) {
    await js(`window.__duo.setDirect(arguments[0])`, t === "direct");
    await waitFor(`video por ${t}`, async () => {
      const st = await js(`return window.__duo.state()`);
      return st.direct === (t === "direct") && st.frameW > 0;
    }, 20000, 500);
    await sleep(3000);
    for (let i = 0; i < REPS; i++) {
      log(`${t}: reposo ${i + 1}/${REPS}`);
      const idle = await measure(`banco ${t} reposo`);
      log(`${t}: decoder`, JSON.stringify((await js(`return window.__duo.state()`)).player));
      results.push({ transport: t, scenario: "reposo", ...idle });
      log(`${t}: ráfaga ${i + 1}/${REPS}`);
      await burst();
      const after = await measure(`banco ${t} tras ráfaga`);
      results.push({ transport: t, scenario: "tras ráfaga", ...after });
      await sleep(2000);
    }
    if (t === "direct" && ZOOM) {
      // Zoom nítido: con zoom 2× el Mac debe pasar a resolución completa, y volver al soltarlo.
      const w0 = (await js(`return window.__duo.state()`)).frameW;
      await js(`window.__duo.zoom(2)`);
      const w1 = await waitFor("captura a resolución completa", async () => {
        const w = (await js(`return window.__duo.state()`)).frameW; return w > w0 && w;
      }, 8000, 200).catch(() => w0);
      log(`zoom 2×: video ${w0} → ${w1} px de ancho`);
      await sleep(1500);
      const z = await measure(`banco ${t} con zoom`);
      results.push({ transport: t, scenario: "con zoom", ...z });
      await js(`window.__duo.zoom(1)`);
      const w2 = await waitFor("vuelta a la resolución normal", async () => {
        const w = (await js(`return window.__duo.state()`)).frameW; return w === w0 && w;
      }, 8000, 200).catch(() => null);
      log(`zoom 1×: video ${w2 ?? "no volvió"} px`);
      await sleep(1500);
      const back = await measure(`banco ${t} tras zoom`);
      results.push({ transport: t, scenario: "tras zoom", ...back });
    }
  }

  writeFileSync(join(ROOT, `bench/results/${stamp}.json`), JSON.stringify({ when: stamp, results }, null, 2));
  console.log("\n transporte  escenario     p50     p90    red   perdidas");
  for (const r of results) {
    const f = (v) => (Number.isFinite(v) ? `${Math.round(v)} ms` : "–").padStart(7);
    console.log(` ${r.transport.padEnd(10)} ${r.scenario.padEnd(12)} ${f(r.totalP50)} ${f(r.totalP90)} ${f(r.netP50)}   ${r.lost}/${r.n + r.lost}`);
  }
  console.log(`\n bench/results/${stamp}.json · log del host: bench/results/${stamp}-host.log`);
  void wrangler; void driver;
}

async function cleanup() {
  if (session) { try { await wd("DELETE", `/session/${session}`); } catch {} }
  for (const p of procs.reverse()) { p.stopping = true; try { process.kill(-p.pid, "SIGTERM"); } catch {} }
  await sleep(800);
  try { execSync(`open "${process.env.HOME}/Applications/MacBook Duo.app"`, { stdio: "ignore" }); log("app instalada abierta de nuevo"); } catch {}
}

main().then(cleanup, async (e) => { console.error("error:", e.message); await cleanup(); process.exit(1); });
process.on("SIGINT", async () => { await cleanup(); process.exit(130); });
