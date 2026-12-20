// Spike WebCodecs (2026-12-19): video del Mac sin la pista de WebRTC.
//
// El host (DirectVideo.swift) manda cada cuadro H.264 (Annex B) en trozos por el canal `video`, confiable y en
// orden. Aquí se rearma, se decodifica con VideoDecoder y se dibuja en un canvas apenas sale del decoder: sin
// jitter buffer. Si el decoder se pierde (error, o el primer cuadro no es keyframe) se pide uno al Mac.
//
// Mensaje: encabezado de 12 bytes little endian + trozo.
//   u32 seq · u16 índice · u16 total de trozos · u8 flags (1 = keyframe) · 3 bytes en cero

import { rewriteSpsInAnnexB } from "./sps";

const HEADER = 12;

export interface DirectStats { fps: number; decodeMs: number; drops: number; keyRequests: number }

export function directVideoSupported() {
  return typeof window !== "undefined" && "VideoDecoder" in window && "EncodedVideoChunk" in window;
}

export class DirectVideoPlayer {
  /** Ancho y alto del último cuadro (px de video). */
  width = 0;
  height = 0;
  /** Cuadro dibujado: para medir latencia y ajustar el layout. */
  onFrame: (canvas: HTMLCanvasElement) => void = () => {};
  onResize: () => void = () => {};

  private ctx: CanvasRenderingContext2D;
  private decoder: VideoDecoder | null = null;
  private codec = "";
  private needKey = true;
  private lastKeyRequest = 0;
  // cuadro en armado
  private seq = -1;
  private parts: Uint8Array[] = [];
  private got = 0;
  private key = false;
  private bytes = 0;
  // estadísticas
  private decoded = 0;
  private decodeSum = 0;
  private drops = 0;
  private keyRequests = 0;
  private started = new Map<number, number>();
  private statsAt = performance.now();
  private closed = false;

  constructor(private canvas: HTMLCanvasElement, private requestKeyframe: () => void) {
    this.ctx = canvas.getContext("2d", { alpha: false, desynchronized: true } as CanvasRenderingContext2DSettings)!;
  }

  push(buf: ArrayBuffer) {
    if (this.closed || buf.byteLength < HEADER) return;
    const v = new DataView(buf);
    const seq = v.getUint32(0, true), idx = v.getUint16(4, true), count = v.getUint16(6, true), key = (v.getUint8(8) & 1) === 1;
    if (idx === 0) {
      if (this.seq !== -1 && this.got < this.parts.length) this.drops++; // el anterior quedó a medias (no debería: canal confiable)
      this.seq = seq; this.parts = new Array(count); this.got = 0; this.key = key; this.bytes = 0;
    } else if (seq !== this.seq) {
      return; // trozo de un cuadro cuyo inicio no vimos
    }
    if (!this.parts[idx]) { this.parts[idx] = new Uint8Array(buf, HEADER); this.got++; this.bytes += buf.byteLength - HEADER; }
    if (this.got === count) this.frameReady();
  }

  private frameReady() {
    let data: Uint8Array = new Uint8Array(this.bytes);
    let o = 0;
    for (const p of this.parts) { data.set(p, o); o += p.byteLength; }
    const key = this.key, seq = this.seq;
    if (key) { const r = rewriteSpsInAnnexB(data); data = r.data; this.spsRewritten = r.ok; }
    this.seq = -1; this.parts = [];

    if (key) {
      const codec = codecFromSps(data);
      if (codec && (codec !== this.codec || !this.decoder || this.decoder.state !== "configured")) this.configure(codec);
      this.needKey = false;
    }
    if (this.needKey || !this.decoder || this.decoder.state !== "configured") { this.askKeyframe(); return; }
    // Si el decoder se atrasa (no debería: decode ~5 ms), botar deltas no sirve (rompe referencias): mejor pedir key.
    if (this.decoder.decodeQueueSize > 6) { this.drops++; this.needKey = true; this.askKeyframe(); return; }

    const ts = seq * 16_667; // µs; solo importa que sea creciente
    this.started.set(ts, performance.now());
    try {
      this.decoder.decode(new EncodedVideoChunk({ type: key ? "key" : "delta", timestamp: ts, data }));
    } catch (e) {
      console.warn("decode", e);
      this.reset();
    }
  }

  private configure(codec: string) {
    this.decoder?.close();
    this.codec = codec;
    this.decoder = new VideoDecoder({
      output: (frame) => this.draw(frame),
      error: (e) => { console.warn("VideoDecoder", e); this.reset(); },
    });
    this.decoder.configure({ codec, optimizeForLatency: true, hardwareAcceleration: "prefer-hardware" });
  }

  private draw(frame: VideoFrame) {
    if (this.closed) { frame.close(); return; }
    const t0 = this.started.get(frame.timestamp);
    if (t0 !== undefined) {
      const ms = performance.now() - t0;
      this.decodeSum += ms; this.decodeAvg = this.decodeAvg ? this.decodeAvg * 0.9 + ms * 0.1 : ms;
      this.started.delete(frame.timestamp);
    }
    const w = frame.displayWidth, h = frame.displayHeight;
    if (w !== this.width || h !== this.height) {
      this.width = this.canvas.width = w;
      this.height = this.canvas.height = h;
      this.onResize();
    }
    this.ctx.drawImage(frame, 0, 0);
    frame.close();
    this.decoded++;
    this.onFrame(this.canvas);
    if (this.started.size > 120) this.started.clear();
  }

  private reset() {
    try { this.decoder?.close(); } catch {}
    this.decoder = null;
    this.needKey = true;
    this.askKeyframe();
  }

  private askKeyframe() {
    const now = performance.now();
    if (now - this.lastKeyRequest < 500) return; // uno en vuelo basta
    this.lastKeyRequest = now;
    this.keyRequests++;
    this.requestKeyframe();
  }

  /** Para el banco: promedio móvil de decode (ms) y cola del decoder, sin reiniciar contadores. */
  decodeAvg = 0;
  spsRewritten = false;
  peek() { return { sps: this.spsRewritten, decodeAvg: Math.round(this.decodeAvg * 10) / 10, queue: this.decoder?.decodeQueueSize ?? -1, w: this.width }; }

  /** Estadísticas desde la última llamada. */
  stats(): DirectStats {
    const now = performance.now(), dt = (now - this.statsAt) / 1000;
    const s = { fps: this.decoded / dt, decodeMs: this.decoded ? this.decodeSum / this.decoded : 0, drops: this.drops, keyRequests: this.keyRequests };
    this.decoded = 0; this.decodeSum = 0; this.drops = 0; this.keyRequests = 0; this.statsAt = now;
    return s;
  }

  close() {
    this.closed = true;
    try { this.decoder?.close(); } catch {}
    this.decoder = null;
  }
}

/** "avc1.PPCCLL" del primer SPS (NAL tipo 7) del keyframe en Annex B. */
function codecFromSps(d: Uint8Array): string | null {
  for (let i = 0; i + 7 < d.length; i++) {
    if (d[i] === 0 && d[i + 1] === 0 && d[i + 2] === 1 && (d[i + 3] & 0x1f) === 7) {
      const hex = (b: number) => b.toString(16).padStart(2, "0");
      return `avc1.${hex(d[i + 4])}${hex(d[i + 5])}${hex(d[i + 6])}`;
    }
  }
  return null;
}
