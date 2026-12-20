// Prueba de latencia de punta a punta: lo que se siente entre tocar algo y verlo cambiar.
//
// El teléfono le pide al Mac que cambie un cuadro de su pantalla (esquina de arriba a la izquierda, negro ↔
// blanco; LatencyMarker en el host) y mira cada cuadro de video que se muestra (requestVideoFrameCallback)
// hasta ver el cambio. Ese tiempo es la vuelta completa: red de ida + dibujo en el Mac + captura + encode +
// red de vuelta + buffer + decode. La respuesta inmediata del Mac (latency.ack) da la parte de red.
import type { Session } from "./session";

export interface LatencyResult { n: number; lost: number; totalP50: number; totalP90: number; netP50: number; samples: number[] }

const N = 20;
const TIMEOUT_MS = 2000;
const MARKER_PT = 40;

type VideoWithRVFC = HTMLVideoElement & { requestVideoFrameCallback?: (cb: (now: number) => void) => number; cancelVideoFrameCallback?: (h: number) => void };

/** De dónde salen los cuadros: la pista de WebRTC (<video>) o el canvas del video directo (spike WebCodecs). */
export interface FrameSource {
  width(): number;
  image(): CanvasImageSource;
  /** Llama a cb con el momento en que se muestra cada cuadro; devuelve cómo dejar de escuchar. */
  subscribe(cb: (now: number) => void): () => void;
}

export function videoSource(el: HTMLVideoElement): FrameSource {
  const video = el as VideoWithRVFC;
  if (!video.requestVideoFrameCallback) throw new Error("Este navegador no informa cuándo muestra cada cuadro");
  return {
    width: () => video.videoWidth,
    image: () => video,
    subscribe(cb) {
      let handle = 0, on = true;
      const tick = (now: number) => { if (!on) return; cb(now); handle = video.requestVideoFrameCallback!(tick); };
      handle = video.requestVideoFrameCallback!(tick);
      return () => { on = false; video.cancelVideoFrameCallback?.(handle); };
    },
  };
}

const pct = (v: number[], q: number) => { const s = [...v].sort((a, b) => a - b); return s.length ? s[Math.min(s.length - 1, Math.floor(s.length * q))] : NaN; };
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

export async function measureLatency(session: Session, src: FrameSource, displayPtWidth: number, mode: string,
  onProgress: (done: number, total: number) => void): Promise<LatencyResult> {
  if (!src.width() || !displayPtWidth) throw new Error("Todavía no llega video del Mac");

  // Muestra del centro del cuadro marcador, en píxeles del video.
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 4;
  const ctx = canvas.getContext("2d", { willReadFrequently: true })!;
  const luminance = () => {
    const k = src.width() / displayPtWidth;
    const c = (MARKER_PT / 2) * k, r = Math.max(2, MARKER_PT * k * 0.15);
    ctx.drawImage(src.image(), c - r, c - r, 2 * r, 2 * r, 0, 0, 4, 4);
    const d = ctx.getImageData(0, 0, 4, 4).data;
    let sum = 0;
    for (let i = 0; i < d.length; i += 4) sum += 0.299 * d[i] + 0.587 * d[i + 1] + 0.114 * d[i + 2];
    return sum / (d.length / 4);
  };

  // Espera, cuadro a cuadro, a que el marcador tenga el color pedido. Devuelve el momento en que se mostró.
  let want: { white: boolean; resolve: (t: number) => void } | null = null;
  const unsubscribe = src.subscribe((now) => {
    if (want) {
      const l = luminance();
      if (want.white ? l > 170 : l < 80) { const w = want; want = null; w.resolve(now); }
    }
  });
  const seen = (white: boolean) => Promise.race([
    new Promise<number>((resolve) => { want = { white, resolve }; }),
    sleep(TIMEOUT_MS).then(() => { want = null; return NaN; }),
  ]);

  const acks = new Map<number, number>();
  session.onLatencyAck = (id) => acks.set(id, performance.now());

  const totals: number[] = [], nets: number[] = [];
  let lost = 0;
  try {
    session.latencyProbe(0, "start");
    if (Number.isNaN(await seen(false))) throw new Error("No se vio el marcador en el video (¿pantalla del Mac bloqueada?)");
    for (let i = 1; i <= N; i++) {
      const t0 = performance.now();
      session.latencyProbe(i, "flip");
      const t = await seen(i % 2 === 1);
      if (Number.isNaN(t)) lost++;
      else totals.push(t - t0);
      const a = acks.get(i);
      if (a) nets.push(a - t0);
      onProgress(i, N);
      await sleep(150 + Math.random() * 250); // sin ritmo fijo: que no quede en fase con los cuadros
    }
  } finally {
    unsubscribe();
    session.latencyProbe(0, "stop");
    session.onLatencyAck = () => {};
  }
  const r: LatencyResult = { n: totals.length, lost, totalP50: pct(totals, 0.5), totalP90: pct(totals, 0.9), netP50: pct(nets, 0.5), samples: totals };
  if (r.n) session.latencyReport({ n: r.n, lost, totalP50: r.totalP50, totalP90: r.totalP90, netP50: r.netP50, mode });
  return r;
}
