// Precisión del teclado Mac al escribir sin mirar (plan-mvp.md § Después del MVP). Dos ayudas, sin cambios visibles:
//
// 1. Corrección de puntería: el pulgar cae corrido respecto de donde apunta, casi siempre igual. Se aprende el
//    desvío promedio (por fila y por mitad del teclado, en unidades de tecla) y se descuenta antes de decidir.
// 2. Teclas que cambian de tamaño por dentro: un toque en el borde entre dos letras va a la que sigue mejor la
//    palabra en curso, según una lista de palabras con frecuencia (public/words). Un toque claro en el centro de
//    una tecla escribe siempre esa tecla: la predicción nunca impide escribir algo raro.
//
// No se reemplaza texto ya escrito (nada de autocorregir al apretar espacio): en la terminal o con código rompe.
// El teléfono no ve el texto del Mac: la "palabra en curso" es lo escrito desde el último espacio, clic o flecha.

export const LETTER = /^[a-zñç]$/;

// ---------- lo escrito ----------
// Se guarda lo escrito desde el último clic/flecha (`tail`), no solo la palabra en curso: así ⌫ hasta la palabra
// anterior (el error se nota después del espacio) devuelve el contexto en vez de apagar la predicción.
//
// Aprender (palabras del diccionario personal y desvíos de la puntería) solo con palabras "confirmadas": las que
// tienen otra palabra completa después. Lo que se borra antes nunca se aprende, y una palabra suelta seguida de ⏎
// (una contraseña, un comando) tampoco.

interface Typed { ch: string; sample?: Sample }
let tail: Typed[] = [];
/** false: se borró más atrás de lo que se sabe; la predicción espera al próximo separador. */
let known = true;
/** Desvíos de los toques ya decididos cuya letra aún no llega (se escribe al soltar). */
let touchQueue: Sample[] = [];

const fold = (s: string) => s.toLowerCase().replace(/ñ/g, "\u0001").normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/\u0001/g, "ñ");

/** La palabra en curso (letras al final de lo escrito), o null si no se sabe. */
function currentWord(): string | null {
  if (!known) return null;
  let w = "";
  for (let i = tail.length - 1; i >= 0 && LETTER.test(tail[i].ch); i--) w = tail[i].ch + w;
  return w;
}

/** Texto que salió hacia el Mac (Keyboard.text). */
export function typed(text: string) {
  for (const ch of fold(text)) {
    if (LETTER.test(ch)) { tail.push({ ch, sample: touchQueue.shift() }); continue; }
    known = true;
    const endsWord = tail.length > 0 && LETTER.test(tail[tail.length - 1].ch);
    tail.push({ ch });
    if (endsWord) confirmBeforeLast();
  }
}

/** Acaba de terminar una palabra: se confirma todo lo anterior a ella (ya tiene una palabra completa después). */
function confirmBeforeLast() {
  let i = tail.length - 2;
  while (i >= 0 && LETTER.test(tail[i].ch)) i--;     // inicio de la palabra que acaba de terminar
  if (i < 0) return;
  const done = tail.slice(0, i + 1);
  tail = tail.slice(i + 1);
  let w = "";
  for (const t of done) {
    if (t.sample) learnOffset(t.sample);
    if (LETTER.test(t.ch)) w += t.ch; else { if (w) learnWord(w); w = ""; }
  }
  if (w) learnWord(w);
}

/** ⌫: se borra la última letra o separador. Más atrás de lo guardado no se sabe qué hay. */
export function backspace() {
  touchQueue = [];
  if (tail.length) tail.pop();
  else known = false;
}

/** El último toque no terminó en letra (pasó a mover el mouse): no se aprende su puntería. */
export function dropTouch() { touchQueue.pop(); }

/** Clic, flecha, ⏎, atajo: el cursor pudo moverse. Lo pendiente se descarta sin aprender. */
export function endWord() {
  tail = [];
  touchQueue = [];
  known = true;
}

// ---------- diccionario personal ----------

const PSTORE = "personalWords";
const PERSONAL_WEIGHT = 2000; // por uso (la lista va por 10 millones: ~5 usos ≈ una palabra común)
const PERSONAL_MIN = 2;       // con un solo uso no pesa (un error que se coló no se vuelve sugerencia)
const PERSONAL_MAX = 5000;    // palabras guardadas; al pasarse se olvidan las menos usadas
let personal: Record<string, number> = (() => { try { return JSON.parse(localStorage.getItem(PSTORE) ?? "{}"); } catch { return {}; } })();
let psaveT: ReturnType<typeof setTimeout> | undefined;

function learnWord(w: string) {
  if (w.length < 2) return;
  personal[w] = Math.min((personal[w] ?? 0) + 1, 50);
  const keys = Object.keys(personal);
  if (keys.length > PERSONAL_MAX) {
    keys.sort((a, b) => personal[a] - personal[b]);
    for (const k of keys.slice(0, keys.length - PERSONAL_MAX)) delete personal[k];
  }
  cache.clear();
  clearTimeout(psaveT);
  psaveT = setTimeout(() => localStorage.setItem(PSTORE, JSON.stringify(personal)), 2000);
}

/** Para la lista de Ajustes: palabras aprendidas, las más usadas primero. */
export function personalWords(): [string, number][] {
  return Object.entries(personal).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
}
export const PERSONAL_ACTIVE = PERSONAL_MIN;

/** Olvidar una palabra (un error que se aprendió). */
export function forgetWord(w: string) {
  delete personal[w];
  cache.clear();
  localStorage.setItem(PSTORE, JSON.stringify(personal));
}

export function resetPersonal() { personal = {}; cache.clear(); localStorage.removeItem(PSTORE); }

// ---------- lista de palabras ----------

let words: string[] = [];
let freqs: Float64Array = new Float64Array(0);
let loading: Promise<void> | null = null;

/** Carga perezosa (una vez, ~190 KB comprimidos; después queda en la caché del navegador). */
export function loadWords(): Promise<void> {
  loading ??= fetch(`${import.meta.env.BASE_URL}words/words.txt`)
    .then((r) => (r.ok ? r.text() : ""))
    .then((txt) => {
      const rows = txt.split("\n").filter(Boolean).map((l) => l.split(" "));
      rows.sort((a, b) => (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0));
      words = rows.map((r) => r[0]);
      freqs = Float64Array.from(rows, (r) => Number(r[1]));
      cache.clear();
    })
    .catch(() => {});
  return loading;
}

/** Primera palabra ≥ prefijo (búsqueda binaria en la lista ordenada). */
function lowerBound(p: string) {
  let lo = 0, hi = words.length;
  while (lo < hi) { const m = (lo + hi) >> 1; if (words[m] < p) lo = m + 1; else hi = m; }
  return lo;
}

const cache = new Map<string, Map<string, number>>();
/** Frecuencia de cada letra siguiente después de `prefix`, sumando las palabras que empiezan así. */
function nextCounts(prefix: string): Map<string, number> {
  let m = cache.get(prefix);
  if (m) return m;
  m = new Map();
  for (let i = lowerBound(prefix); i < words.length && words[i].startsWith(prefix); i++) {
    const c = words[i][prefix.length];
    if (c) m.set(c, (m.get(c) ?? 0) + freqs[i]);
  }
  for (const w in personal) {
    if (personal[w] < PERSONAL_MIN || w.length <= prefix.length || !w.startsWith(prefix)) continue;
    const c = w[prefix.length];
    m.set(c, (m.get(c) ?? 0) + personal[w] * PERSONAL_WEIGHT);
  }
  if (cache.size > 500) cache.clear();
  cache.set(prefix, m);
  return m;
}

/** Probabilidad de cada letra como la siguiente, suavizada con la frecuencia general de letras (así una palabra
 *  que no está en la lista, un nombre o un comando, igual se puede escribir). null si no hay lista o contexto. */
function nextProbs(prefix: string): ((c: string) => number) | null {
  if (!words.length) return null;
  const uni = nextCounts("");
  let uniTotal = 0; for (const v of uni.values()) uniTotal += v;
  const m = nextCounts(prefix);
  let total = 0; for (const v of m.values()) total += v;
  const LAMBDA = total ? 0.75 : 0; // prefijo desconocido: solo la frecuencia general (casi neutra)
  return (c) => LAMBDA * ((m.get(c) ?? 0) / (total || 1)) + (1 - LAMBDA) * ((uni.get(c) ?? 0) / uniTotal) + 1e-4;
}

// ---------- corrección de puntería ----------

/** Un toque: fila (0–4), mitad (0 izquierda, 1 derecha) y desvío respecto del centro de la tecla elegida. */
interface Sample { cell: string; dx: number; dy: number }
type Offset = { dx: number; dy: number; n: number };

const STORE = "touchOffsets";
let offsets: Record<string, Offset> = (() => { try { return JSON.parse(localStorage.getItem(STORE) ?? "{}"); } catch { return {}; } })();
let saveT: ReturnType<typeof setTimeout> | undefined;

const ALPHA = 0.04;   // promedio móvil: ~25 toques para moverse; lento a propósito, un toque malo no lo cambia
const MAX_OFF = 0.35; // nunca corre más de un tercio de tecla
const MIN_N = 20;     // con pocos toques no se corrige

function learnOffset(s: Sample) {
  const o = offsets[s.cell] ?? { dx: 0, dy: 0, n: 0 };
  // Toques muy fuera (dedo que resbaló, tecla vecina a propósito) no enseñan nada.
  if (Math.abs(s.dx) > 0.7 || Math.abs(s.dy) > 0.7) return;
  o.dx += (s.dx - o.dx) * ALPHA;
  o.dy += (s.dy - o.dy) * ALPHA;
  o.n++;
  offsets[s.cell] = o;
  clearTimeout(saveT);
  saveT = setTimeout(() => localStorage.setItem(STORE, JSON.stringify(offsets)), 2000);
}

function offsetFor(cell: string) {
  const o = offsets[cell];
  if (!o || o.n < MIN_N) return { dx: 0, dy: 0 };
  const k = Math.min(1, (o.n - MIN_N) / 40); // entra de a poco
  const clamp = (v: number) => Math.max(-MAX_OFF, Math.min(MAX_OFF, v * k));
  return { dx: clamp(o.dx), dy: clamp(o.dy) };
}

export function resetCalibration() { offsets = {}; localStorage.removeItem(STORE); }

// ---------- respaldo ----------
// En iOS, borrar la web app de la pantalla de inicio borra su almacenamiento, y reinstalarla es la
// única forma de que tome un icono o nombre nuevos. El respaldo es texto (va por el portapapeles):
// palabras aprendidas y calibración del toque. Nada secreto: el emparejamiento no va aquí.
// Sin botón en la interfaz: se usó para reinstalar con el icono nuevo. Volver a exponerlo cuando cambie
// el origen (renombrar el Worker), porque eso también deja la PWA con almacenamiento vacío.

const BACKUP_TAG = "tinybook-teclado";

export function exportBackup(): string {
  return JSON.stringify({ app: BACKUP_TAG, v: 1, words: personal, offsets });
}

/** Combina un respaldo con lo actual (no borra nada). Devuelve cuántas palabras trajo, o null si no es un respaldo. */
export function importBackup(text: string): number | null {
  let b: { app?: string; words?: Record<string, number>; offsets?: Record<string, Offset> };
  try { b = JSON.parse(text.trim()); } catch { return null; }
  if (b?.app !== BACKUP_TAG || typeof b.words !== "object") return null;
  let n = 0;
  for (const [w, c] of Object.entries(b.words ?? {})) {
    if (typeof c !== "number" || w.length < 2) continue;
    personal[w] = Math.min(Math.max(personal[w] ?? 0, c), 50); n++;
  }
  for (const [cell, o] of Object.entries(b.offsets ?? {})) {
    if (typeof o?.n !== "number") continue;
    if (!offsets[cell] || offsets[cell].n < o.n) offsets[cell] = { dx: +o.dx || 0, dy: +o.dy || 0, n: o.n };
  }
  cache.clear();
  localStorage.setItem(PSTORE, JSON.stringify(personal));
  localStorage.setItem(STORE, JSON.stringify(offsets));
  return n;
}

// ---------- decisión ----------

export interface KeyBox<K> { key: K; letter: string | null; row: number; x: number; y: number; w: number; h: number }

let enabled = localStorage.getItem("predict") !== "0";
export function predictOn() { return enabled; }
export function setPredict(on: boolean) { enabled = on; localStorage.setItem("predict", on ? "1" : "0"); }

const CORE = 0.3;   // dentro del 60 % central de la tecla, el toque es claro: gana la tecla
const SIGMA = 0.45; // dispersión del toque, en teclas
const BETA = 0.7;   // peso de la palabra frente al lugar del toque (<1: el toque manda más)
const REACH = 24;   // px: más lejos de toda tecla no es un intento de tecla

const dist2 = (px: number, py: number, b: KeyBox<unknown>) => {
  const dx = Math.max(b.x - px, 0, px - (b.x + b.w)), dy = Math.max(b.y - py, 0, py - (b.y + b.h));
  return dx * dx + dy * dy;
};

/**
 * Qué tecla toca un dedo en (px, py), en coordenadas del escenario. `pending`: letras ya apretadas y aún no
 * soltadas (al escribir con dos pulgares la anterior se escribe al soltar). `plain`: sin ⌘ ⌃ ⌥ (con ellos son
 * atajos y no hay palabra que predecir).
 */
export function resolve<K>(boxes: KeyBox<K>[], px: number, py: number, pending: string, plain: boolean): KeyBox<K> | null {
  // Tecla geométrica: la que contiene el punto, o la más cercana (huecos entre teclas).
  const nearest = (x: number, y: number) => {
    let best: KeyBox<K> | null = null, bd = Infinity;
    for (const b of boxes) { const d = dist2(x, y, b); if (d < bd) { bd = d; best = b; } }
    return bd <= REACH * REACH ? best : null;
  };
  const raw = nearest(px, py);
  if (!raw || !enabled || !raw.letter || !plain) return raw;

  const half = px < (boxes.reduce((a, b) => Math.max(a, b.x + b.w), 0) / 2) ? 0 : 1;
  const cell = `${innerWidth > innerHeight ? "h" : "v"}${raw.row}${half}`;
  const off = offsetFor(cell);
  const cx = px - off.dx * raw.w, cy = py - off.dy * raw.h;
  const geo = nearest(cx, cy) ?? raw;
  const record = (b: KeyBox<K>) => {
    if (b.letter) touchQueue.push({ cell, dx: (px - (b.x + b.w / 2)) / b.w, dy: (py - (b.y + b.h / 2)) / b.h });
    return b;
  };
  if (!geo.letter) return geo;

  const ux = (cx - (geo.x + geo.w / 2)) / geo.w, uy = (cy - (geo.y + geo.h / 2)) / geo.h;
  const w = currentWord();
  const prefix = w === null ? null : w + pending;
  const probs = prefix === null ? null : nextProbs(prefix);
  if (!probs || (Math.abs(ux) < CORE && Math.abs(uy) < CORE)) return record(geo);

  // Borde de la tecla: compiten las letras vecinas, por lugar del toque × probabilidad en la palabra.
  let best = geo, bestS = -Infinity;
  for (const b of boxes) {
    if (!b.letter) continue;
    const dx = (cx - (b.x + b.w / 2)) / geo.w, dy = (cy - (b.y + b.h / 2)) / geo.h;
    if (dx * dx + dy * dy > 1.6) continue; // solo vecinas
    const s = -(dx * dx + dy * dy) / (2 * SIGMA * SIGMA) + BETA * Math.log(probs(b.letter));
    if (s > bestS) { bestS = s; best = b; }
  }
  if (best !== geo) corrections++;
  return record(best);
}

/** Cuántas veces la predicción eligió otra tecla que la geométrica (para el diagnóstico en Ajustes). */
export let corrections = 0;
