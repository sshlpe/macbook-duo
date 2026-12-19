// Confirmación al tocar una tecla o hacer clic: un "tic" de sonido corto, sintetizado (sin archivos), y una
// vibración donde se pueda. Safari en iOS no implementa la Vibration API (WebKit se opone); en iPhone se usa
// el truco del interruptor nativo (<input type="checkbox" switch>, iOS 18+): un clic en su <label> da un
// tic háptico, solo dentro de un gesto que active la página (click/pointerup/touchend). Ojo: iOS reciente
// expone navigator.vibrate sin que haga nada, así que en iPhone no se usa aunque exista.
// Sesión de audio "ambient": respeta el modo silencio del iPhone y no corta la música de otras apps.
let ctx: AudioContext | null = null;
let buf: AudioBuffer | null = null;

export let soundOn = localStorage.getItem("keySound") !== "0";
export function setSound(on: boolean) { soundOn = on; localStorage.setItem("keySound", on ? "1" : "0"); }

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

function ensure(): AudioContext {
  if (ctx) return ctx;
  const nav = navigator as Navigator & { audioSession?: { type: string } };
  if (nav.audioSession && !macPlayback) nav.audioSession.type = "ambient";
  ctx = new AudioContext();
  // ~18 ms: un golpe de ruido muy amortiguado más un tono de 1.8 kHz, parecido al teclado de iOS.
  const sr = ctx.sampleRate, n = Math.round(sr * 0.018);
  buf = ctx.createBuffer(1, n, sr);
  const d = buf.getChannelData(0);
  for (let i = 0; i < n; i++) {
    const t = i / sr;
    d[i] = ((Math.random() * 2 - 1) * 0.5 + Math.sin(2 * Math.PI * 1800 * t) * 0.5) * Math.exp(-t / 0.0035);
  }
  return ctx;
}

// iOS solo deja arrancar el audio dentro de un gesto que active la página (soltar el dedo, clic).
function unlock() { if (!soundOn) return; const c = ensure(); if (c.state !== "running") void c.resume(); }
for (const ev of ["touchend", "click"]) document.addEventListener(ev, unlock, { capture: true, passive: true });

/** Un tic. Se puede llamar al apoyar el dedo: si el audio aún no se desbloqueó, ese primer toque es mudo. */
export function tick() {
  if (!soundOn) return;
  const c = ensure();
  if (c.state !== "running") { void c.resume(); return; }
  const src = c.createBufferSource();
  src.buffer = buf;
  const g = c.createGain();
  g.gain.value = 0.35;
  src.connect(g).connect(c.destination);
  src.start();
}

const isIOS = /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);

/** Vibración corta. Llamarla desde un evento que active la página (click, pointerup, touchend). */
let lastHaptic = 0;
export function haptic() {
  if (!soundOn) return;
  // Se llama desde pointerup y desde click (no está claro cuál acepta iOS): uno solo por toque.
  const now = performance.now();
  if (now - lastHaptic < 120) return;
  lastHaptic = now;
  if (!isIOS) { navigator.vibrate?.(8); return; }
  const label = document.createElement("label");
  label.ariaHidden = "true";
  label.style.display = "none";
  const input = document.createElement("input");
  input.type = "checkbox";
  input.setAttribute("switch", "");
  label.appendChild(input);
  document.head.appendChild(label);
  label.click();
  document.head.removeChild(label);
}
