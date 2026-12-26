// Conexión del viewer: señalización firmada, RTCPeerConnection, DataChannels y autenticación (seguridad.md).
// Reconecta solo: al caerse la red, al cerrarse el WebSocket y al volver la PWA a primer plano.
import { BENCH, BENCH_PX } from "./bench";
import {
  CHANNELS, PROTOCOL_REVISION, PROTOCOL_VERSION,
  type ClientInfo, type HostInfo, type HostUpdateState, type ControlMessage, type Cursor, type DisplayState, type DisplayThumb, type MacDisplay, type InputMessage, type MotionMessage,
  type PairDeniedReason, type SignalMessage, type Stats as StatsMsg,
} from "./protocol.gen";
import { fingerprint, signAuth, signalKey, signalSignature } from "./crypto";
import { savePairing, type Pairing } from "./pairing";
import { Diag } from "./diag";
import { ScreenAwake } from "./awake";

export type Phase =
  | { kind: "idle" }
  | { kind: "signaling" }        // conectando con el servidor
  | { kind: "waiting-host" }     // el Mac no está conectado al servidor
  | { kind: "negotiating" }      // WebRTC en curso
  | { kind: "authenticating" }
  | { kind: "connected"; hostName: string }
  | { kind: "denied"; reason: PairDeniedReason }
  | { kind: "error"; message: string };

export interface Stats {
  rttMs?: number; fps?: number; width?: number; height?: number; kbps?: number; route?: string; codec?: string;
  audioBufferMs?: number; audioConcealPct?: number; audioStretchPct?: number; audioLost?: number;
  /** Relevo TURN para esta conexión: disponible, o por qué no (tope del mes, sin configurar…). */
  relay?: string;
  /** Receptor, por intervalo: espera en el jitter buffer y decode por cuadro (ms), cuadros descartados. */
  jitterMs?: number; decodeMs?: number; dropped?: number;
  /** Emisor (lo reporta el Mac): fps enviados, encode por cuadro, motivo de la limitación. */
  tx?: { fps?: number; encodeMs?: number; limitedBy?: string; encoder?: string; problem?: StatsMsg["problem"]; locked?: boolean };
}

export class Session {
  phase: Phase = { kind: "idle" };
  onPhase: (p: Phase) => void = () => {};
  onStream: (s: MediaStream | null) => void = () => {};
  /** El sonido del Mac, aparte del video: se reproduce en su propio <audio> (ver Viewer, sonido del Mac). */
  onAudio: (s: MediaStream | null) => void = () => {};
  onStats: (s: Stats) => void = () => {};
  /** Cada mensaje de teclado que se manda (para reconocer la contraseña escrita, lib/unlockpass.ts). */
  onInput: (m: InputMessage) => void = () => {};
  onDisplay: (d: DisplayState) => void = () => {};
  /** Monitores del Mac (al conectar y cuando se conecta o desconecta uno). */
  onDisplays: (d: MacDisplay[]) => void = () => {};
  /** Miniaturas de los monitores, en respuesta a requestThumbs. */
  onThumbs: (t: DisplayThumb[]) => void = () => {};
  /** Prueba de latencia (lib/latency.ts): el host recibió la prueba id. */
  onLatencyAck: (id: number) => void = () => {};
  /** Spike WebCodecs: cada mensaje del canal `video` (trozos de cuadros H.264, ver lib/directvideo.ts). */
  onVideoChunk: (data: ArrayBuffer) => void = () => {};
  /** Con video directo, las estadísticas del decoder propio (no hay inbound-rtp de video). */
  directStats: (() => { fps: number; decodeMs: number; drops: number; keyRequests: number }) | null = null;
  private prevDcBytes: number | null = null;
  /** Por dónde pedir el video al conectar (y al cambiarlo con la sesión abierta). */
  videoTransport: { mode: "webrtc" | "direct"; mbps: number } = { mode: "webrtc", mbps: 20 };
  onCursor: (c: Cursor) => void = () => {};
  /** Texto nuevo en el portapapeles del Mac. */
  onClipboard: (text: string) => void = () => {};
  /** Quién es el host (de pair.ok). null: un host anterior a la revisión 2 del protocolo, que no lo manda. */
  host: HostInfo | null = null;
  onHost: (h: HostInfo | null) => void = () => {};
  /** En qué va la actualización del host pedida con requestHostUpdate. */
  onHostUpdate: (s: HostUpdateState) => void = () => {};

  private ws: WebSocket | null = null;
  private pc: RTCPeerConnection | null = null;
  private control: RTCDataChannel | null = null;
  private input: RTCDataChannel | null = null;
  private motion: RTCDataChannel | null = null;
  private video: RTCDataChannel | null = null;
  private iceQueue: RTCIceCandidateInit[] = [];
  /** Lo último que mandó el servidor (antes de cada oferta). null: servidor sin TURN, solo STUN. */
  private turn: { iceServers: RTCIceServer[]; relay: boolean; reason?: string } | null = null;
  private retry: ReturnType<typeof setTimeout> | null = null;
  private backoff = 1000;
  private stopped = true;
  private hostPresent = false;
  private statsTimer: ReturnType<typeof setInterval> | null = null;
  private prevBytes: number | null = null;
  private prevIn: { jb: number; jbn: number; dec: number; decn: number; drop: number } | null = null;
  private prevAudio: { jb: number; jbn: number; n: number; hid: number; acc: number; lost: number } | null = null;
  private lastTx: Stats["tx"];
  /** Archivos en camino al Mac: id → promesa que resuelve el file.saved (o rechaza el file.error). */
  private uploads = new Map<string, { ok: (name: string) => void; fail: (e: Error) => void }>();
  private watchdog: ReturnType<typeof setTimeout> | null = null;
  /**
   * Latido: el host manda stats por control cada segundo. Al volver de segundo plano iOS deja la conexión
   * muerta pero "connected" hasta ~30 s: ahí, sin mensajes en 4 s se reconecta enseguida (`resumed`).
   * El resto del tiempo se espera más: control comparte la asociación SCTP con el video, y un atasco del wifi
   * retrasa los dos sin que la conexión esté muerta (cortes del 2026-12-24). Con paquetes llegando, 10 s; sin
   * nada de nada, 7 s.
   */
  private lastControlAt = 0;
  private lastNetAt = 0;
  private prevNet = -1;
  private resumed = false;
  private diag: Diag;
  private awake = new ScreenAwake();
  private graceUntil = 0;
  private hiddenAt = 0;
  private liveness: ReturnType<typeof setInterval> | null = null;

  constructor(private pairing: Pairing, private origin = location.origin) {
    this.diag = new Diag(pairing.macId);
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "hidden") {
        this.hiddenAt = Date.now();
        if (!this.stopped) this.diag.add(`a segundo plano o bloqueado (${this.phase.kind})`);
        return;
      }
      if (this.stopped) return;
      const away = Date.now() - this.hiddenAt;
      this.diag.add(`de vuelta tras ${Math.round(away / 1000)} s`);
      this.resumed = true;
      if (this.phase.kind !== "connected") {
        // Tras un rato suspendido el WebSocket puede seguir "abierto" sin estarlo: se abre uno nuevo.
        this.reconnectNow(away > 3000);
      } else {
        this.graceUntil = Date.now() + 1500; // si la conexión sigue viva, el próximo stats llega en ≤1 s
      }
    });
    this.liveness = setInterval(() => this.checkLiveness(), 500);
    addEventListener("online", () => { if (!this.stopped) { this.diag.add("red: volvió"); this.reconnectNow(); } });
    addEventListener("offline", () => { if (!this.stopped) this.diag.add("red: sin conexión"); });
  }

  async start() {
    this.stopped = false;
    await this.connectSignaling();
  }

  stop() {
    this.stopped = true;
    if (this.retry) clearTimeout(this.retry);
    // Aviso explícito: sin él el Mac espera ~25 s a que WebRTC falle, y mientras tanto la pantalla virtual
    // (E4) sigue achicando el escritorio del Mac.
    this.send({ t: "bye", reason: "viewer-stop" });
    this.closePeer();
    this.ws?.close(1000);
    this.ws = null;
    this.setPhase({ kind: "idle" });
  }

  /** input: confiable y ordenado (botones, sync). Solo después de pair.ok; el Host igual lo descartaría antes. */
  sendInput(msg: InputMessage) {
    if (this.phase.kind === "connected" && this.input?.readyState === "open") { this.onInput(msg); this.input.send(JSON.stringify(msg)); }
  }

  /** motion: no confiable y sin orden (movimientos y scroll). Si se pierde uno, el siguiente pointer.sync corrige. */
  sendMotion(msg: MotionMessage) {
    if (this.phase.kind === "connected" && this.motion?.readyState === "open") this.motion.send(JSON.stringify(msg));
  }

  // ---------- señalización ----------

  private async connectSignaling() {
    if (this.stopped) return;
    this.setPhase({ kind: "signaling" });
    const ts = Math.floor(Date.now() / 1000);
    const key = await signalKey(this.pairing.roomSecret);
    const sig = await signalSignature(key, this.pairing.macId, "viewer", ts);
    const url = new URL("/signal", this.origin);
    url.protocol = url.protocol === "http:" ? "ws:" : "wss:";
    url.search = new URLSearchParams({ role: "viewer", mac: this.pairing.macId, ts: String(ts), sig }).toString();

    const ws = new WebSocket(url);
    this.ws = ws;
    ws.onopen = () => { this.backoff = 1000; };
    ws.onmessage = (e) => {
      let msg: SignalMessage;
      try { msg = JSON.parse(e.data); } catch { return; }
      this.onSignal(msg);
    };
    ws.onclose = (e) => {
      if (this.ws !== ws) return;
      this.ws = null;
      if (!this.stopped) this.diag.add(`servidor: conexión cerrada (${e.code})`);
      // 4001: otra pestaña o la PWA tomó el lugar de esta. No hay que pelear por la sala.
      if (e.code === 4001) { this.setPhase({ kind: "error", message: "Se abrió otra sesión con este computador." }); this.stopped = true; return; }
      if (this.phase.kind !== "connected") this.scheduleRetry();
    };
  }

  private send(msg: SignalMessage) {
    if (this.ws?.readyState === WebSocket.OPEN) this.ws.send(JSON.stringify(msg));
  }

  private async onSignal(msg: SignalMessage) {
    switch (msg.t) {
      case "presence": {
        // El DO manda presencia al conectarse cualquiera de los dos: es la única señal para pedir oferta.
        this.hostPresent = msg.host;
        const busy = ["negotiating", "authenticating", "connected"].includes(this.phase.kind);
        if (!msg.host && !busy) this.setPhase({ kind: "waiting-host" });
        if (msg.host && !busy) {
          this.setPhase({ kind: "negotiating" });
          this.send({ t: "join", viewerId: this.pairing.deviceId });
        }
        break;
      }
      case "turn":
        this.turn = { iceServers: msg.iceServers, relay: msg.relay, reason: msg.reason };
        break;
      case "sdp":
        if (msg.sdp.type === "offer") await this.answer(msg.sdp.sdp);
        break;
      case "ice":
        if (!this.pc) return;
        if (this.pc.remoteDescription) await this.pc.addIceCandidate(msg.candidate).catch(() => {});
        else this.iceQueue.push(msg.candidate);
        break;
      case "bye":
        if (msg.reason === "replaced") {
          this.stopped = true;
          this.closePeer();
          this.setPhase({ kind: "error", message: "Se abrió otra sesión con este computador." });
        }
        break;
    }
  }

  private scheduleRetry() {
    if (this.stopped || this.retry) return;
    this.retry = setTimeout(() => { this.retry = null; this.connectSignaling(); }, this.backoff);
    this.backoff = Math.min(this.backoff * 2, 15000);
  }

  private checkLiveness() {
    if (this.stopped || this.phase.kind !== "connected" || document.visibilityState !== "visible") return;
    const now = Date.now();
    const silent = now - this.lastControlAt, net = now - this.lastNetAt;
    const limit = this.resumed ? 4000 : net < 3000 ? 10000 : 7000;
    if (now < this.graceUntil || silent < limit) return;
    this.diag.add(`sin noticias del computador hace ${(silent / 1000).toFixed(1)} s, último paquete hace ${(net / 1000).toFixed(1)} s: reconectando`);
    this.closePeer();
    this.setPhase({ kind: "signaling" });
    this.reconnectNow(true);
  }

  private reconnectNow(fresh = false) {
    if (this.retry) { clearTimeout(this.retry); this.retry = null; }
    this.backoff = 1000;
    if (!fresh && this.ws?.readyState === WebSocket.OPEN) this.send({ t: "join", viewerId: this.pairing.deviceId });
    else { this.ws?.close(); this.ws = null; this.connectSignaling(); }
  }

  // ---------- WebRTC ----------

  private async answer(sdp: string) {
    this.closePeer();
    this.setPhase({ kind: "negotiating" });
    const pc = new RTCPeerConnection({ iceServers: this.turn?.iceServers ?? [{ urls: "stun:stun.cloudflare.com:3478" }] });
    this.pc = pc;
    this.iceQueue = [];
    this.control = pc.createDataChannel("control", { negotiated: true, id: CHANNELS.control.id, ordered: true });
    this.input = pc.createDataChannel("input", { negotiated: true, id: CHANNELS.input.id, ordered: true });
    this.motion = pc.createDataChannel("motion", { negotiated: true, id: CHANNELS.motion.id, ordered: false, maxRetransmits: 0 });
    this.video = pc.createDataChannel("video", { negotiated: true, id: CHANNELS.video.id, ordered: true });
    this.video.binaryType = "arraybuffer";
    this.video.onmessage = (e) => this.onVideoChunk(e.data as ArrayBuffer);
    this.control.onopen = () => this.sendHello();
    this.control.onmessage = (e) => { this.lastControlAt = Date.now(); this.resumed = false; this.onControl(JSON.parse(e.data)); };

    pc.ontrack = (e) => {
      // El audio va por su cuenta: con el video directo la pista de video de WebRTC no trae cuadros, y un <video>
      // sin cuadros no arranca nunca (el audio que iba en él tampoco sonaba). Además conserva el búfer adaptativo
      // del receptor: con 0, como el video, cualquier irregularidad de la red se oía como corte o aceleración.
      if (e.track.kind === "audio") { this.onAudio(new MediaStream([e.track])); return; }
      if ("jitterBufferTarget" in e.receiver) {
        try { (e.receiver as RTCRtpReceiver & { jitterBufferTarget: number }).jitterBufferTarget = 0; } catch {}
      }
      this.onStream(e.streams[0] ?? new MediaStream([e.track]));
    };
    pc.onicecandidate = (e) => { if (e.candidate) this.send({ t: "ice", candidate: e.candidate.toJSON() as never }); };
    pc.onconnectionstatechange = () => {
      if (this.pc !== pc) return;
      if (this.phase.kind === "connected" || pc.connectionState === "failed") this.diag.add(`WebRTC: ${pc.connectionState}`);
      if (pc.connectionState === "failed" || pc.connectionState === "closed") {
        this.closePeer();
        // Sin relevo por el tope del mes, en una red que no deja conexión directa: reintentar no sirve.
        if (pc.connectionState === "failed" && this.turn?.reason === "quota") {
          this.setPhase({ kind: "error", message: "Esta red no permite conexión directa y usaste todo el relevo del mes. Prueba con otra red (otro wifi o datos móviles)." });
          return;
        }
        if (!this.stopped) { this.setPhase({ kind: "signaling" }); this.reconnectNow(); }
      }
    };

    await pc.setRemoteDescription({ type: "offer", sdp });
    for (const c of this.iceQueue.splice(0)) await pc.addIceCandidate(c).catch(() => {});
    await pc.setLocalDescription(await pc.createAnswer());
    this.send({ t: "sdp", sdp: { type: "answer", sdp: pc.localDescription!.sdp } });
  }

  private closePeer() {
    if (this.statsTimer) { clearInterval(this.statsTimer); this.statsTimer = null; }
    for (const u of this.uploads.values()) u.fail(new Error("se cortó la conexión"));
    this.uploads.clear();
    this.pc?.close();
    this.pc = this.control = this.input = this.motion = this.video = null;
    this.onStream(null);
    this.onAudio(null);
  }

  // ---------- autenticación ----------

  private sendHello() {
    this.setPhase({ kind: "authenticating" });
    this.sendControl({ t: "hello", v: PROTOCOL_VERSION, rev: PROTOCOL_REVISION, deviceId: this.pairing.deviceId, client: clientInfo() });
    if (this.pairing.pendingCode) {
      this.sendControl({
        t: "pair.register", deviceId: this.pairing.deviceId, name: this.pairing.deviceName,
        publicKey: this.pairing.publicKey, code: this.pairing.pendingCode,
      });
    }
  }

  private async onControl(msg: ControlMessage) {
    switch (msg.t) {
      case "pair.challenge": {
        const viewerFp = fingerprint(this.pc?.localDescription?.sdp);
        const hostFp = fingerprint(this.pc?.remoteDescription?.sdp);
        if (!viewerFp || !hostFp) { this.setPhase({ kind: "error", message: "No se encontró el fingerprint DTLS." }); return; }
        const sig = await signAuth(this.pairing.keys, msg.nonce, viewerFp, hostFp);
        this.sendControl({ t: "pair.response", deviceId: this.pairing.deviceId, sig });
        break;
      }
      case "pair.ok":
        if (this.pairing.pendingCode) {
          this.pairing.pendingCode = null;
          if (msg.hostName) this.pairing.hostName = msg.hostName;
          await savePairing(this.pairing).catch((e) => console.error("no se pudo guardar el emparejamiento", e));
        }
        this.host = msg.host ?? null;
        if (this.host && this.pairing.platform !== this.host.platform) {
          this.pairing.platform = this.host.platform;
          await savePairing(this.pairing).catch(() => {});
        }
        this.onHost(this.host);
        this.setPhase({ kind: "connected", hostName: msg.hostName ?? this.pairing.hostName });
        this.startStats();
        this.diag.flush((events) => this.sendControl({ t: "client.log", events }));
        if (this.audioWanted) this.sendControl({ t: "audio.set", on: true });
        if (this.videoTransport.mode === "direct") this.sendControl({ t: "video.transport", ...this.videoTransport });
        break;
      case "host.update.state":
        this.onHostUpdate(msg);
        break;
      case "display.state":
        this.onDisplay(msg);
        break;
      case "display.list":
        this.onDisplays(msg.displays);
        break;
      case "display.thumbs":
        this.onThumbs(msg.thumbs);
        break;
      case "latency.ack":
        this.onLatencyAck(msg.id);
        break;
      case "cursor":
        this.onCursor(msg);
        break;
      case "clipboard.changed":
        this.onClipboard(msg.text);
        break;
      case "file.saved":
        this.uploads.get(msg.id)?.ok(msg.name);
        break;
      case "file.error":
        this.uploads.get(msg.id)?.fail(new Error(msg.reason));
        break;
      case "stats":
        this.lastTx = { fps: msg.fps, encodeMs: msg.encodeMs, limitedBy: msg.limitedBy, encoder: msg.encoder, problem: msg.problem, locked: msg.locked };
        break;
      case "pair.denied":
        this.stopped = true;
        this.setPhase({ kind: "denied", reason: msg.reason });
        this.closePeer();
        this.ws?.close(1000);
        break;
    }
  }

  /** Pide al host buscar o instalar su versión nueva (lo autoriza este dispositivo, ya autenticado). */
  requestHostUpdate(action: "check" | "install") {
    if (this.phase.kind === "connected") this.sendControl({ t: "host.update", action });
  }

  /** Sonido del Mac: se recuerda para pedirlo de nuevo en cada reconexión. */
  private audioWanted = false;
  setAudio(on: boolean) {
    this.audioWanted = on;
    this.sendControl({ t: "audio.set", on });
  }

  /** Pone texto en el portapapeles del Mac; con paste, además pulsa ⌘V. */
  setClipboard(text: string, paste: boolean) {
    this.sendControl({ t: "clipboard.set", text, paste });
  }

  /** Cambia por dónde llega el video (spike WebCodecs). Con la sesión abierta se aplica al tiro. */
  setVideoTransport(mode: "webrtc" | "direct", mbps: number) {
    this.videoTransport = { mode, mbps };
    if (this.phase.kind === "connected") this.sendControl({ t: "video.transport", mode, mbps });
  }
  /** Zoom nítido: captura a resolución completa del Mac mientras hay zoom (solo video directo). */
  setCaptureDetail(full: boolean) { if (this.phase.kind === "connected") this.sendControl({ t: "capture.detail", full }); }
  /** El decoder directo perdió el hilo (error o empezó sin keyframe): pide uno al Mac. */
  requestKeyframe() { if (this.phase.kind === "connected") this.sendControl({ t: "stream.keyframe" }); }

  latencyProbe(id: number, phase: "start" | "flip" | "stop") { this.sendControl({ t: "latency.probe", id, phase }); }
  latencyReport(r: { n: number; lost: number; totalP50: number; totalP90: number; netP50: number; mode: string }) {
    this.sendControl({ t: "latency.report", ...r });
  }

  /** Pide al Host la pantalla con la forma del área de video (E4). Solo con la sesión autenticada. */
  requestDisplay(req: { mode: "virtual" | "mirror"; px: { w: number; h: number }; uiScale: number; target?: number }) {
    if (this.phase.kind !== "connected") return;
    if (BENCH) req = { ...req, px: BENCH_PX };
    // target es el monitor elegido: en espejo se transmite tal cual; en virtual, es el que la virtual reemplaza.
    this.sendControl({ t: "display.request", mode: req.mode, px: req.px, uiScale: req.uiScale, fps: 60,
      ...(req.target ? (req.mode === "mirror" ? { target: req.target } : { replace: req.target }) : {}) });
  }

  /** Pide una miniatura de cada monitor (al abrir el selector). Llegan por onThumbs. */
  requestThumbs() {
    if (this.phase.kind === "connected") this.sendControl({ t: "display.thumbs.get" });
  }

  /**
   * Manda un archivo al Mac (~/Downloads) por un DataChannel propio (protocolo.md: "file:<id>"). Devuelve el
   * nombre con que quedó guardado. Con control de flujo: no se encolan más de 4 MiB, así un video de 1 GB no
   * llena la memoria del teléfono ni frena el video del Mac.
   */
  async sendFile(file: File, onProgress: (sent: number) => void): Promise<string> {
    const pc = this.pc;
    if (!pc || this.phase.kind !== "connected") throw new Error("sin conexión con el computador");
    const id = crypto.randomUUID();
    const ch = pc.createDataChannel(`file:${id}`, { ordered: true });
    ch.binaryType = "arraybuffer";
    ch.bufferedAmountLowThreshold = 1 << 20;
    const result = new Promise<string>((ok, fail) => this.uploads.set(id, { ok, fail }));
    const closed = new Promise<never>((_, fail) => { ch.onclose = () => fail(new Error("se cortó la conexión")); });
    result.catch(() => {}); closed.catch(() => {});
    try {
      await Promise.race([new Promise<void>((ok) => { ch.onopen = () => ok(); }), closed]);
      ch.send(JSON.stringify({ name: file.name || "archivo", size: file.size, mime: file.type }));
      const CHUNK = 64 << 10;
      for (let off = 0; off < file.size; off += CHUNK) {
        if (ch.bufferedAmount > 4 << 20) {
          await Promise.race([new Promise<void>((ok) => { ch.onbufferedamountlow = () => ok(); }), closed]);
        }
        if (ch.readyState !== "open") throw new Error("se cortó la conexión");
        ch.send(await file.slice(off, off + CHUNK).arrayBuffer());
        onProgress(Math.max(0, off + CHUNK - ch.bufferedAmount));
      }
      ch.send("end");
      // El Mac contesta por control cuando el archivo ya está con su nombre final.
      const name = await Promise.race([result, closed.catch((e) => result.then((n) => n, () => { throw e; }))]);
      onProgress(file.size);
      return name;
    } finally {
      this.uploads.delete(id);
      ch.onclose = null;
    }
  }

  private sendControl(msg: ControlMessage) {
    if (this.control?.readyState === "open") this.control.send(JSON.stringify(msg));
  }

  // ---------- estadísticas ----------

  private startStats() {
    if (this.statsTimer) clearInterval(this.statsTimer);
    this.prevBytes = null;
    this.prevIn = null;
    this.prevAudio = null;
    this.prevNet = -1;
    this.lastTx = undefined;
    this.lastNetAt = Date.now();
    this.statsTimer = setInterval(async () => {
      const pc = this.pc;
      if (!pc) return;
      const report = await pc.getStats();
      const s: Stats = {};
      let net = 0;
      report.forEach((r) => {
        // Cualquier paquete que llegue cuenta como señal de vida, también los latidos de ICE.
        if (r.type === "transport") net += r.bytesReceived ?? 0;
        if (r.type === "candidate-pair") net += (r.bytesReceived ?? 0) + (r.responsesReceived ?? 0) + (r.requestsReceived ?? 0);
        if (r.type === "inbound-rtp" && r.kind === "video") {
          s.fps = r.framesPerSecond; s.width = r.frameWidth; s.height = r.frameHeight;
          if (this.prevBytes != null) s.kbps = ((r.bytesReceived - this.prevBytes) * 8) / 1000;
          this.prevBytes = r.bytesReceived;
          const cur = { jb: r.jitterBufferDelay ?? 0, jbn: r.jitterBufferEmittedCount ?? 0, dec: r.totalDecodeTime ?? 0, decn: r.framesDecoded ?? 0, drop: r.framesDropped ?? 0 };
          const p = this.prevIn;
          if (p) {
            if (cur.jbn > p.jbn) s.jitterMs = ((cur.jb - p.jb) / (cur.jbn - p.jbn)) * 1000;
            if (cur.decn > p.decn) s.decodeMs = ((cur.dec - p.dec) / (cur.decn - p.decn)) * 1000;
            s.dropped = cur.drop - p.drop;
          }
          this.prevIn = cur;
          const codec = report.get(r.codecId);
          if (codec) s.codec = codec.mimeType.replace("video/", "");
        }
        if (r.type === "inbound-rtp" && r.kind === "audio") {
          const cur = { jb: r.jitterBufferDelay ?? 0, jbn: r.jitterBufferEmittedCount ?? 0, n: r.totalSamplesReceived ?? 0,
            hid: r.concealedSamples ?? 0, acc: (r.removedSamplesForAcceleration ?? 0) + (r.insertedSamplesForDeceleration ?? 0),
            lost: r.packetsLost ?? 0 };
          const p = this.prevAudio;
          if (p && cur.n > p.n) {
            const n = cur.n - p.n;
            if (cur.jbn > p.jbn) s.audioBufferMs = ((cur.jb - p.jb) / (cur.jbn - p.jbn)) * 1000;
            s.audioConcealPct = ((cur.hid - p.hid) / n) * 100;
            s.audioStretchPct = ((cur.acc - p.acc) / n) * 100;
            s.audioLost = cur.lost - p.lost;
          }
          this.prevAudio = cur;
        }
        if (r.type === "data-channel" && r.label === "video" && this.directStats) {
          if (this.prevDcBytes != null) s.kbps = ((r.bytesReceived - this.prevDcBytes) * 8) / 1000;
          this.prevDcBytes = r.bytesReceived;
        }
        if (r.type === "transport" && r.selectedCandidatePairId) {
          const pair = report.get(r.selectedCandidatePairId);
          if (pair?.currentRoundTripTime != null) s.rttMs = pair.currentRoundTripTime * 1000;
          const local = pair && report.get(pair.localCandidateId);
          const remote = pair && report.get(pair.remoteCandidateId);
          if (local) s.route = local.candidateType === "relay" || remote?.candidateType === "relay" ? "relevo TURN (video limitado a 3 Mbps)"
            : local.candidateType === "host" ? "red local" : "internet directo";
        }
      });
      if (net !== this.prevNet) { this.prevNet = net; this.lastNetAt = Date.now(); }
      if (this.directStats) {
        const d = this.directStats();
        Object.assign(s, { fps: d.fps, decodeMs: d.decodeMs, dropped: d.drops + d.keyRequests, jitterMs: 0, codec: "H264 directo" });
      }
      s.tx = this.lastTx;
      s.relay = !this.turn ? "no configurado en el servidor" : this.turn.relay ? "disponible"
        : this.turn.reason === "quota" ? "usaste el tope del mes" : "no disponible ahora";
      this.onStats(s);
      // El Mac lo registra junto a sus números de encode: así se ve en un solo log dónde se va el tiempo.
      if (this.control?.readyState === "open") {
        this.control.send(JSON.stringify({ t: "stats", rttMs: s.rttMs, fps: s.fps, kbps: s.kbps, jitterMs: s.jitterMs, decodeMs: s.decodeMs, dropped: s.dropped,
          audioBufferMs: s.audioBufferMs, audioConcealPct: s.audioConcealPct, audioStretchPct: s.audioStretchPct, audioLost: s.audioLost }));
      }
    }, 1000);
  }

  private setPhase(p: Phase) {
    // Si la negociación o la verificación se cuelgan (el Mac se cayó a mitad), se vuelve a pedir oferta.
    if (this.watchdog) { clearTimeout(this.watchdog); this.watchdog = null; }
    if (p.kind === "negotiating" || p.kind === "authenticating") {
      this.watchdog = setTimeout(() => { if (!this.stopped) { this.closePeer(); this.reconnectNow(); } }, 20000);
    }
    this.phase = p;
    // La pantalla del teléfono no se bloquea sola durante la sesión ni mientras se reconecta; sin computador, sí.
    if (p.kind === "connected") this.awake.set(true);
    else if (["idle", "waiting-host", "denied", "error"].includes(p.kind)) this.awake.set(false);
    this.onPhase(p);
  }
}

export function clientInfo(): ClientInfo {
  const nav = navigator as Navigator & { devicePosture?: { type: string } };
  const vp = (window as Window & { viewport?: { segments?: DOMRect[] } }).viewport;
  const posture = nav.devicePosture?.type;
  return {
    viewport: { w: innerWidth, h: innerHeight },
    dpr: devicePixelRatio,
    posture: posture === "folded" || posture === "continuous" ? posture : "unknown",
    segments: (vp?.segments ?? []).map((r) => ({ x: r.x, y: r.y, w: r.width, h: r.height })),
    standalone: matchMedia("(display-mode: standalone)").matches,
    userAgent: navigator.userAgent,
  };
}
