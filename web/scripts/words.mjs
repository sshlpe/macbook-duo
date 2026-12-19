// Arma web/public/words/words.txt: palabras para la predicción del teclado (lib/predict.ts).
// Fuente: FrequencyWords de Hermit Dave (OpenSubtitles 2018), datos CC-BY-SA 4.0:
//   https://github.com/hermitdave/FrequencyWords — content/2018/{es,en}/{es,en}_50k.txt
// Uso: node scripts/words.mjs <es_50k.txt> <en_50k.txt>
// Formato de salida: "palabra frecuencia" por línea, en minúscula y sin tildes (la ñ se queda: es otra tecla).
// El inglés pesa menos (comandos, términos técnicos); el español es el idioma principal.
import { readFileSync, writeFileSync } from "node:fs";

const [es, en] = process.argv.slice(2);
if (!es || !en) { console.error("uso: node scripts/words.mjs <es_50k.txt> <en_50k.txt>"); process.exit(1); }

const norm = (w) => w.toLowerCase().replace(/ñ/g, "\u0001").normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/\u0001/g, "ñ");
function load(path, top, weight) {
  const rows = readFileSync(path, "utf8").split("\n").map((l) => l.trim().split(" ")).filter((r) => r.length === 2);
  const total = rows.reduce((s, r) => s + Number(r[1]), 0);
  const out = new Map();
  for (const [w, c] of rows) {
    const n = norm(w);
    if (!/^[a-zñç]+$/.test(n)) continue;
    if (out.size >= top && !out.has(n)) continue;
    out.set(n, (out.get(n) ?? 0) + (Number(c) / total) * 1e7 * weight); // por 10 millones
  }
  return out;
}
const all = load(es, 30000, 1);
for (const [w, f] of load(en, 15000, 0.35)) all.set(w, (all.get(w) ?? 0) + f);
const lines = [...all].map(([w, f]) => [w, Math.max(1, Math.round(f))]).sort((a, b) => b[1] - a[1]).map(([w, f]) => `${w} ${f}`);
writeFileSync(new URL("../public/words/words.txt", import.meta.url), lines.join("\n") + "\n");
console.log(`${lines.length} palabras`);
