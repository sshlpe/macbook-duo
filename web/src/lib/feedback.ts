// Confirmación al tocar una tecla o hacer clic: un "tic" de sonido corto, sintetizado (sin archivos), y una
// vibración donde se pueda. Safari en iOS no implementa la Vibration API (WebKit se opone); en iPhone se usa
// el truco del interruptor nativo (<input type="checkbox" switch>, iOS 18+): un clic en su <label> da un
// tic háptico, solo dentro de un gesto que active la página (click/pointerup/touchend). Ojo: iOS reciente
// expone navigator.vibrate sin que haga nada, así que en iPhone no se usa aunque exista.
// Sesión de audio "ambient": respeta el modo silencio del iPhone y no corta la música de otras apps.
let ctx: AudioContext | null = null;
/** Variantes de la tecla normal y de las grandes (espacio, ⏎, ⌫, ⇧): se elige una al azar en cada toque. */
let small: AudioBuffer[] = [];
let big: AudioBuffer[] = [];

export let soundOn = localStorage.getItem("keySound") !== "0";
export function setSound(on: boolean) { soundOn = on; localStorage.setItem("keySound", on ? "1" : "0"); }
export let hapticOn = localStorage.getItem("keyHaptic") !== "0";
export function setHaptic(on: boolean) { hapticOn = on; localStorage.setItem("keyHaptic", on ? "1" : "0"); }

let macPlayback = false;
/**
 * Con el sonido del Mac activo la sesión pasa a "playback": si no, el modo silencio lo apagaría y otra app
 * con música lo cortaría. Sin él se vuelve a "ambient" (el tic de las teclas no molesta).
 */
export function setMacPlayback(on: boolean) {
  macPlayback = on;
  const nav = navigator as Navigator & { audioSession?: { type: string } };
  if (nav.audioSession) nav.audioSession.type = on ? "playback" : "ambient";
}

/**
 * Tecla mecánica "thocky/creamy" por síntesis modal: modos amortiguados (frecuencia, caída, nivel) excitados
 * por un golpe corto. Graves y medios redondos (la caja), un "clac" de fondo de recorrido muy breve y filtrado,
 * y casi nada de agudos (sin "ping" de resorte ni siseo). `pitch` y `body` varían por variante y por tamaño.
 */
function keySound(c: AudioContext, pitch: number, body: number): AudioBuffer {
  const sr = c.sampleRate, dur = 0.07 * body, n = Math.round(sr * dur);
  const b = c.createBuffer(1, n, sr);
  const d = b.getChannelData(0);
  const modes: [number, number, number][] = [
    [190, 0.022, 0.55],  // caja: el "thock"
    [430, 0.012, 0.60],  // cuerpo de la tecla
    [780, 0.006, 0.30],
    [1650, 0.0025, 0.16], // fondo de recorrido: el "clac", muy corto
    [3100, 0.0009, 0.05],
  ];
  const ph = modes.map(() => Math.random() * 0.3);
  let noise = 0, peak = 0;
  for (let i = 0; i < n; i++) {
    const t = i / sr;
    const attack = Math.min(1, t / 0.0007);
    let v = 0;
    for (let m = 0; m < modes.length; m++) {
      const [f, tau, a] = modes[m];
      v += a * Math.sin(2 * Math.PI * f * pitch * t + ph[m]) * Math.exp(-t / (tau * body));
    }
    noise += ((Math.random() * 2 - 1) - noise) * 0.12; // ruido con paso bajo: el roce, sin siseo
    v += noise * 0.5 * Math.exp(-t / 0.002);
    d[i] = v * attack;
    peak = Math.max(peak, Math.abs(d[i]));
  }
  for (let i = 0; i < n; i++) d[i] /= peak || 1; // misma sonoridad en todas las variantes
  return b;
}

function ensure(): AudioContext {
  if (ctx) return ctx;
  const nav = navigator as Navigator & { audioSession?: { type: string } };
  if (nav.audioSession && !macPlayback) nav.audioSession.type = "ambient";
  ctx = new AudioContext();
  // 6 variantes por tamaño (±4 % de tono): escribir rápido no suena a ametralladora.
  for (let i = 0; i < 6; i++) {
    const jitter = 0.96 + Math.random() * 0.08;
    small.push(keySound(ctx, jitter, 1));
    big.push(keySound(ctx, jitter * 0.82, 1.35)); // con estabilizador: más grave y largo
  }
  return ctx;
}

// Al salir de la app iOS deja el contexto "interrupted" y al volver resume() no siempre lo recupera (las teclas
// quedaban mudas después de ir a Ajustes). Se cierra al salir y el próximo toque arma uno nuevo.
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState !== "hidden" || !ctx) return;
  void ctx.close();
  ctx = null; small = []; big = [];
});

// iOS solo deja arrancar el audio dentro de un gesto que active la página (soltar el dedo, clic).
function unlock() { if (!soundOn) return; const c = ensure(); if (c.state !== "running") void c.resume(); }
for (const ev of ["touchend", "click"]) document.addEventListener(ev, unlock, { capture: true, passive: true });

/** Un toque de tecla (`big`: espacio, ⏎, ⌫, ⇧). Si el audio aún no se desbloqueó, ese primer toque es mudo. */
export function tick(size: "small" | "big" = "small") {
  if (!soundOn) return;
  const c = ensure();
  if (c.state !== "running") {
    // "interrupted" (llamada, Siri, otra app con audio) sin salir de la app: también se rehace.
    if ((c.state as string) === "interrupted") { void c.close(); ctx = null; small = []; big = []; ensure().resume(); }
    else void c.resume();
    return;
  }
  const set = size === "big" ? big : small;
  const src = c.createBufferSource();
  src.buffer = set[Math.floor(Math.random() * set.length)];
  const g = c.createGain();
  g.gain.value = (size === "big" ? 0.5 : 0.42) * (0.9 + Math.random() * 0.2);
  src.connect(g).connect(c.destination);
  src.start();
}

const isIOS = /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);

// ---------- vibración ----------
// iOS no implementa la Vibration API. Probado en el Duo (iOS 26, app instalada): un <input switch> vibra solo
// cuando el dedo lo toca de verdad; cambiarlo desde código (label.click(), en click, pointerup o touchend) no
// vibra. Por eso en iPhone cada tecla lleva encima un interruptor invisible (MacKeyboard, `.hz`) y haptic() no
// hace nada. Fuera de iOS se usa navigator.vibrate.
export const hapticByTouch = isIOS;

/** Vibración corta donde se pueda hacer desde código (Android). En iPhone, ver hapticByTouch. */
export function haptic() {
  if (!hapticOn || isIOS) return;
  navigator.vibrate?.(8);
}
