#!/usr/bin/env node
// Prueba de multipantalla sin un segundo monitor: DuoDisplayProbe --hold-fake crea un "monitor falso" a la
// derecha de la integrada, con una ventana de prueba en cada pantalla (desde el host son ventanas de otra app),
// y Safari hace de teléfono contra un host de desarrollo y el Worker local (como bench/run.mjs).
//
//   node bench/multi.mjs [--no-build]
//
// Comprueba: la virtual reemplaza a la principal y el monitor falso sigue extendido con su ventana; las
// miniaturas; cambiar al monitor falso lleva su ventana a la virtual; recrear la virtual (otro tamaño) la
// mantiene; volver a la principal y desconectar la devuelven a su lugar.
// Mientras corre (~1 min) no uses el Mac. Cierra la app instalada y la vuelve a abrir al terminar.
import { spawn, execSync } from "node:child_process";
import { mkdirSync, mkdtempSync, createWriteStream } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..");
const BUILD = !process.argv.includes("--no-build");
const PORT = 8787, WD = 4444;
const ORIGIN = `http://127.0.0.1:${PORT}`;
const APP = join(ROOT, "host-mac/build.noindex/Tinybook.app/Contents/MacOS/DuoHost");
const PROBE = join(ROOT, "host-mac/.build/release/DuoDisplayProbe");

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const log = (...a) => console.log(`[${new Date().toISOString().slice(11, 19)}]`, ...a);
const procs = [];
let session = null;
const checks = [];

async function waitFor(what, fn, ms = 30000, every = 300) {
  const end = Date.now() + ms;
  for (;;) {
    try { const v = await fn(); if (v) return v; } catch {}
    if (Date.now() > end) throw new Error(`no llegó: ${what}`);
    await sleep(every);
  }
}
function start(name, cmd, argv, opts = {}) {
  const p = spawn(cmd, argv, { stdio: ["ignore", "pipe", "pipe"], detached: true, ...opts });
  procs.push(p);
  p.on("exit", (code) => { if (!p.stopping) log(`${name} terminó (${code})`); });
  return p;
}
async function wd(method, path, body) {
  const r = await fetch(`http://127.0.0.1:${WD}${path}`, {
    method, headers: { "content-type": "application/json" }, body: body ? JSON.stringify(body) : undefined,
  });
  const j = await r.json();
  if (!r.ok) throw new Error(`webdriver ${path}: ${j.value?.message ?? r.status}`);
  return j.value;
}
const js = (script, ...a) => wd("POST", `/session/${session}/execute/sync`, { script, args: a });
const displays = () => js(`return window.__duo.displays()`);

/** Lo último que informó el probe sobre sus ventanas: { MacBook/Integrada: "...", MonitorFalso: "..." }. */
let windowLine = "";
function where(name) {
  const part = windowLine.replace(/^ventana: /, "").split(" | ").find((p) => p.startsWith(name));
  return part ?? "";
}
function check(name, ok, detail) {
  checks.push({ name, ok, detail });
  log(`${ok ? "✅" : "❌"} ${name}${detail ? ` · ${detail}` : ""}`);
}

async function main() {
  mkdirSync(join(ROOT, "bench/results"), { recursive: true });
  if (BUILD) {
    log("compilando web, host y probe…");
    execSync("npm --prefix web run build", { cwd: ROOT, stdio: "ignore" });
    execSync("./scripts/bundle.sh", { cwd: join(ROOT, "host-mac"), stdio: "ignore" });
    execSync("swift build -c release --product DuoDisplayProbe", { cwd: join(ROOT, "host-mac"), stdio: "ignore" });
  }

  log("monitor falso…");
  const probe = start("probe", PROBE, ["--hold-fake", "240"]);
  let fakeId = null;
  probe.stdout.on("data", (b) => {
    for (const line of b.toString().split("\n")) {
      const m = line.match(/monitor falso listo: id (\d+)/);
      if (m) fakeId = Number(m[1]);
      if (line.startsWith("ventana: ")) { windowLine = line; log(line); }
    }
  });
  await waitFor("monitor falso", () => fakeId, 20000);
  await sleep(1000);
  const homeFake = where("MonitorFalso");

  log("Worker local…");
  start("wrangler", "npx", ["wrangler", "dev", "--port", String(PORT), "--ip", "127.0.0.1"], { cwd: join(ROOT, "cloud") });
  await waitFor("Worker local", async () => (await fetch(ORIGIN)).ok, 60000, 500);

  log("cerrando la app instalada…");
  try { execSync(`osascript -e 'tell application id "io.github.sshlpe.tinybook" to quit'`, { stdio: "ignore" }); } catch {}
  await sleep(1500);

  log("host de desarrollo…");
  const store = mkdtempSync(join(tmpdir(), "duo-bench-"));
  const host = start("host", APP, [], {
    env: { ...process.env, DUO_STORE_DIR: store, DUO_SERVER: ORIGIN, DUO_DEV_PAIR: "1", DUO_EXCLUDE_APP: "com.apple.Safari" },
  });
  const stamp = new Date().toISOString().replace(/[:.]/g, "-").slice(0, 19);
  const hostFile = createWriteStream(join(ROOT, `bench/results/${stamp}-multi-host.log`));
  let link = null;
  const onLine = (buf) => {
    for (const line of buf.toString().split("\n")) {
      if (!line) continue;
      if (!line.includes("enlace de pairing")) hostFile.write(line + "\n");
      if (/ventanas:|pantalla virtual|miniaturas|monitores:|reemplazado/.test(line)) log("  host:", line.replace(/^\[[^\]]+\] /, ""));
      const m = line.match(/enlace de pairing \(dev\): (\S+)/);
      if (m) link = m[1];
    }
  };
  host.stdout.on("data", onLine);
  host.stderr.on("data", onLine);
  await waitFor("enlace de pairing del host", () => link, 30000);

  log("Safari…");
  start("safaridriver", "safaridriver", ["-p", String(WD)]);
  await waitFor("safaridriver", async () => (await fetch(`http://127.0.0.1:${WD}/status`)).ok, 10000);
  session = (await wd("POST", "/session", { capabilities: { alwaysMatch: { browserName: "safari" } } })).sessionId;
  await wd("POST", `/session/${session}/window/rect`, { x: 0, y: 0, width: 1100, height: 720 });
  await wd("POST", `/session/${session}/url`, { url: link.replace(/^[^#]+/, `${ORIGIN}/?bench`) });
  await waitFor("conexión", async () => {
    const st = await js(`return window.__duo ? window.__duo.state() : null`);
    return st && st.phase === "connected" && st.displayW > 0;
  }, 45000, 500);
  log("conectado");

  // 1. La virtual reemplaza a la principal; el monitor falso sigue extendido con su ventana.
  let d = await waitFor("estado con dos monitores", async () => { const x = await displays(); return x.list.length === 2 && x.state?.mode === "virtual" && x; }, 15000);
  const main = d.list.find((x) => x.main);
  log("monitores:", d.list.map((x) => `${x.name} ${x.id}${x.main ? " (principal)" : ""} x=${x.frame?.x}`).join(", "));
  check("la virtual reemplaza a la principal", d.state.replaces === main.id, `replaces=${d.state.replaces}`);
  await sleep(1500);
  check("la ventana del monitor falso sigue en él", where("MonitorFalso").includes("→ MonitorFalso") && !where("MonitorFalso").includes("OCULTA"), where("MonitorFalso"));
  check("la ventana de la principal pasa a la virtual", where("Integrada").includes("→ Tinybook"), where("Integrada"));

  // 2. Miniaturas.
  await js(`window.__duo.picker()`);
  d = await waitFor("miniaturas", async () => { const x = await displays(); return x.thumbs.length === 2 && x; }, 10000).catch(() => null);
  check("llega una miniatura por monitor", !!d, d ? `${d.thumbs.length}` : "no llegaron");

  // 3. Cambiar al monitor falso: su ventana va a la virtual.
  await js(`window.__duo.choose(arguments[0])`, fakeId);
  d = await waitFor("virtual en lugar del monitor falso", async () => { const x = await displays(); return x.state?.replaces === fakeId && x; }, 20000).catch(() => null);
  check("la virtual reemplaza al monitor falso", !!d);
  await sleep(2000);
  check("la ventana del monitor falso está en la virtual", where("MonitorFalso").includes("→ Tinybook") && !where("MonitorFalso").includes("OCULTA"), where("MonitorFalso"));
  check("la ventana de la principal vuelve a ella", where("Integrada").includes("→ Integrada"), where("Integrada"));

  // 4. Otro tamaño (como rotar): se recrea la virtual y la ventana la sigue.
  await js(`window.__duo.uiScale(0.65)`);
  await sleep(4000);
  check("tras recrear la virtual la ventana sigue en ella", where("MonitorFalso").includes("→ Tinybook") && !where("MonitorFalso").includes("OCULTA"), where("MonitorFalso"));

  // 5. Volver a la principal: la ventana vuelve a su monitor, a su lugar.
  await js(`window.__duo.choose(arguments[0])`, main.id);
  await waitFor("virtual en lugar de la principal", async () => (await displays()).state?.replaces === main.id, 20000).catch(() => null);
  await sleep(2000);
  check("la ventana vuelve al monitor falso, a su lugar", where("MonitorFalso") === homeFake, `${where("MonitorFalso")} (antes ${homeFake})`);

  // 6. Al monitor falso otra vez y desconectar: la ventana vuelve.
  await js(`window.__duo.choose(arguments[0])`, fakeId);
  await waitFor("virtual en lugar del monitor falso", async () => (await displays()).state?.replaces === fakeId, 20000).catch(() => null);
  await sleep(2000);
  await js(`window.__duo.disconnect()`);
  await sleep(4000);
  check("al desconectar la ventana vuelve al monitor falso", where("MonitorFalso") === homeFake, `${where("MonitorFalso")} (antes ${homeFake})`);
  check("al desconectar la principal recupera su ventana", where("Integrada").includes("→ Integrada"), where("Integrada"));

  const bad = checks.filter((c) => !c.ok).length;
  console.log(`\n${checks.length - bad}/${checks.length} comprobaciones bien · log del host: bench/results/${stamp}-multi-host.log`);
  process.exitCode = bad ? 1 : 0;
}

async function cleanup() {
  if (session) { try { await wd("DELETE", `/session/${session}`); } catch {} }
  for (const p of procs.reverse()) { p.stopping = true; try { process.kill(-p.pid, "SIGTERM"); } catch {} }
  await sleep(800);
  try { execSync(`open "${process.env.HOME}/Applications/Tinybook.app"`, { stdio: "ignore" }); log("app instalada abierta de nuevo"); } catch {}
}

main().then(cleanup, async (e) => { console.error("error:", e.message); await cleanup(); process.exit(1); });
process.on("SIGINT", async () => { await cleanup(); process.exit(130); });
