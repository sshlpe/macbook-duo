// GENERADO por shared/protocol/gen.mjs a partir de schema.json. No editar a mano.
/* eslint-disable */

export const PROTOCOL_VERSION = 1;
export const PROTOCOL_REVISION = 3;
export const SIGNAL_HKDF_INFO = "duo-signal-v1";
export const AUTH_CONTEXT = "duo-auth-v1";
export const PAIR_CODE_TTL_S = 120;
export const SIGNAL_SKEW_S = 60;
export const CHANNELS = {
  "control": {
    "name": "control",
    "id": 0,
    "ordered": true
  },
  "input": {
    "name": "input",
    "id": 1,
    "ordered": true
  },
  "motion": {
    "name": "motion",
    "id": 2,
    "ordered": false,
    "maxRetransmits": 0
  },
  "video": {
    "name": "video",
    "id": 3,
    "ordered": true
  }
} as const;

export interface Size {
  w: number;
  h: number;
}

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** Un monitor real del Mac (sin la pantalla virtual). */
export interface MacDisplay {
  id: number;
  name: string;
  pt: Size;
  main: boolean;
  builtin: boolean;
  frame?: Rect;
}

/** Miniatura fija de lo que muestra un monitor (el reemplazado por la virtual: lo que muestra la virtual). */
export interface DisplayThumb {
  id: number;
  jpeg: string;
  w: number;
  h: number;
}

export type SessionDescriptionType = "offer" | "answer";
export interface SessionDescription {
  type: SessionDescriptionType;
  sdp: string;
}

export interface IceServer {
  urls: string[];
  username?: string;
  credential?: string;
}

export interface IceCandidate {
  candidate: string;
  sdpMid?: string;
  sdpMLineIndex?: number;
  usernameFragment?: string;
}

export type ClientInfoPosture = "folded" | "continuous" | "unknown";
export interface ClientInfo {
  viewport: Size;
  dpr: number;
  posture: ClientInfoPosture;
  segments: Rect[];
  standalone?: boolean;
  userAgent?: string;
}

export type HostInfoPlatform = "mac" | "windows";
/** Quién es el host, en pair.ok. El teléfono compara rev con su PROTOCOL_REVISION: si el host tiene menos, le ofrece actualizarse antes de usarlo. Sin este objeto, es un host anterior a la revisión 2. */
export interface HostInfo {
  platform: HostInfoPlatform;
  version: string;
  rev: number;
  canUpdate?: boolean;
}

export interface GestureCaps {
  continuous: boolean;
}

/** DO → cliente: quién está conectado al Room. */
export interface Presence {
  t: "presence";
  host: boolean;
  viewer: boolean;
}

/** DO → los dos: servidores ICE para la próxima conexión. relay=false: sin relevo TURN (reason: quota | usage-unavailable | error). */
export interface Turn {
  t: "turn";
  iceServers: IceServer[];
  relay: boolean;
  reason?: string;
}

/** Viewer → Host (por el DO): pide una oferta nueva. */
export interface Join {
  t: "join";
  viewerId: string;
}

export interface Sdp {
  t: "sdp";
  sdp: SessionDescription;
}

export interface Ice {
  t: "ice";
  candidate: IceCandidate;
}

export interface Bye {
  t: "bye";
  reason: string;
}

/** Viewer → Host, al abrir el canal control. */
export interface Hello {
  t: "hello";
  v: number;
  deviceId: string;
  client: ClientInfo;
  rev?: number;
}

/** Viewer → Host, solo la primera vez. publicKey: SPKI DER en base64url. */
export interface PairRegister {
  t: "pair.register";
  deviceId: string;
  name: string;
  publicKey: string;
  code: string;
}

/** Host → Viewer. nonce: 32 bytes en base64url. */
export interface PairChallenge {
  t: "pair.challenge";
  nonce: string;
}

/** Viewer → Host. sig: ECDSA P-256 (r||s, 64 bytes, base64url) sobre authMessage(). */
export interface PairResponse {
  t: "pair.response";
  deviceId: string;
  sig: string;
}

export interface PairOk {
  t: "pair.ok";
  hostName?: string;
  host?: HostInfo;
}

export type PairDeniedReason = "version" | "unknown-device" | "bad-code" | "bad-signature" | "fingerprint" | "timeout";
export interface PairDenied {
  t: "pair.denied";
  reason: PairDeniedReason;
}

export type HostUpdateAction = "check" | "install";
/** teléfono → host (autenticado): buscar una versión nueva o instalarla. install no pide confirmación en el host: la da el dispositivo emparejado. El host contesta con host.update.state. */
export interface HostUpdate {
  t: "host.update";
  action: HostUpdateAction;
}

export type HostUpdateStateState = "checking" | "current" | "available" | "downloading" | "installing" | "failed" | "unsupported";
/** host → teléfono: en qué va la actualización. installing es lo último que llega: después el host se reinicia y el teléfono reconecta solo. */
export interface HostUpdateState {
  t: "host.update.state";
  state: HostUpdateStateState;
  version?: string;
  message?: string;
}

export type DisplayRequestMode = "virtual" | "mirror";
export interface DisplayRequest {
  t: "display.request";
  mode: DisplayRequestMode;
  px: Size;
  uiScale: number;
  fps: number;
  target?: number;
  replace?: number;
}

export type VideoTransportMode = "webrtc" | "direct";
/** teléfono → host, al conectar: por dónde va el video. webrtc: la pista de video de siempre. direct (spike WebCodecs): cuadros H.264 por el canal video, sin jitter buffer en el teléfono; mbps fija el bitrate. */
export interface VideoTransport {
  t: "video.transport";
  mode: VideoTransportMode;
  mbps?: number;
}

/** teléfono → host (solo video directo): full = capturar a la resolución real del Mac (Retina) mientras hay zoom; false = a los píxeles del teléfono. No cambia la pantalla del Mac, solo cuántos píxeles tiene el video. */
export interface CaptureDetail {
  t: "capture.detail";
  full: boolean;
}

export type LatencyProbePhase = "start" | "flip" | "stop";
/** teléfono → host: prueba de latencia de punta a punta. start muestra un cuadro negro en la esquina de arriba a la izquierda de la pantalla transmitida, flip lo pone blanco (id impar) o negro (id par), stop lo quita. El host contesta cada uno con latency.ack. */
export interface LatencyProbe {
  t: "latency.probe";
  id: number;
  phase: LatencyProbePhase;
}

/** host → teléfono: recibió la prueba id (mide la ida y vuelta de la red). */
export interface LatencyAck {
  t: "latency.ack";
  id: number;
  size: number;
}

/** teléfono → host: resultado de la prueba, para el log del Mac. */
export interface LatencyReport {
  t: "latency.report";
  n: number;
  lost: number;
  totalP50: number;
  totalP90: number;
  netP50: number;
  mode: string;
}

/** host → teléfono: los monitores del Mac, al autenticar y cada vez que cambian (se conecta o desconecta uno). */
export interface DisplayList {
  t: "display.list";
  displays: MacDisplay[];
}

export type DisplayStateMode = "virtual" | "mirror";
export interface DisplayState {
  t: "display.state";
  mode: DisplayStateMode;
  px: Size;
  pt: Size;
  displayId: number;
  replaces?: number;
}

/** teléfono → host: al abrir el selector de pantallas. El host contesta con display.thumbs. */
export interface DisplayThumbsGet {
  t: "display.thumbs.get";
}

/** host → teléfono: una miniatura por monitor (~320 px de ancho). */
export interface DisplayThumbs {
  t: "display.thumbs";
  thumbs: DisplayThumb[];
}

export interface StreamKeyframe {
  t: "stream.keyframe";
}

/** Teléfono → host, tras pair.ok: lo que anotó el teléfono desde la última conexión (cortes, segundo plano, red). El host lo copia a su registro. Opcional: un host que no lo conoce lo ignora, por eso no sube la revisión. */
export interface ClientLog {
  t: "client.log";
  events: string[];
}

export type StatsProblem = "no-display" | "blocked" | "capture";
export interface Stats {
  t: "stats";
  rttMs?: number;
  fps?: number;
  kbps?: number;
  encoder?: string;
  encodeMs?: number;
  limitedBy?: string;
  problem?: StatsProblem;
  locked?: boolean;
  jitterMs?: number;
  decodeMs?: number;
  dropped?: number;
  audioBufferMs?: number;
  audioConcealPct?: number;
  audioStretchPct?: number;
  audioLost?: number;
}

export interface Capabilities {
  t: "capabilities";
  actions: string[];
  gestures: GestureCaps;
}

export interface ScreenshotNew {
  t: "screenshot.new";
  id: string;
  thumb: string;
  bytes: number;
}

export interface ScreenshotGet {
  t: "screenshot.get";
  id: string;
}

export interface AudioSet {
  t: "audio.set";
  on: boolean;
}

export interface FileSaved {
  t: "file.saved";
  id: string;
  name: string;
}

export interface FileError {
  t: "file.error";
  id: string;
  reason: string;
}

export interface ClipboardChanged {
  t: "clipboard.changed";
  text: string;
}

export interface ClipboardSet {
  t: "clipboard.set";
  text: string;
  paste?: boolean;
}

export interface Cursor {
  t: "cursor";
  x: number;
  y: number;
  shape: string;
}

export interface Move {
  t: "move";
  dx: number;
  dy: number;
}

export interface MoveTo {
  t: "moveTo";
  x: number;
  y: number;
}

export type ScrollPhase = "began" | "changed" | "ended" | "momentum";
export interface Scroll {
  t: "scroll";
  dx: number;
  dy: number;
  phase: ScrollPhase;
}

export interface PointerSync {
  t: "pointer.sync";
  x: number;
  y: number;
}

export type ButtonB = "left" | "right" | "middle";
export interface Button {
  t: "button";
  b: ButtonB;
  down: boolean;
  clicks: number;
}

export type KeyMods = "meta" | "shift" | "alt" | "ctrl" | "fn";
/** code = KeyboardEvent.code */
export interface Key {
  t: "key";
  code: string;
  down: boolean;
  mods: KeyMods[];
  raw?: boolean;
}

export type TextInsertThen = "enter";
export interface TextInsert {
  t: "text.insert";
  text: string;
  then?: TextInsertThen;
}

/** Desbloquear Windows (modo VPS). El host lo ignora si no está en la pantalla de contraseña: así la contraseña no termina escrita en otra ventana. Solo se manda si stats.locked. */
export interface Unlock {
  t: "unlock";
  password: string;
}

export interface Shortcut {
  t: "shortcut";
  keys: string[];
  raw?: boolean;
}

export interface SysKey {
  t: "sysKey";
  key: string;
  down: boolean;
}

export type GestureKind = "magnify" | "rotate" | "smartMagnify" | "swipe" | "dockSwipe";
export type GesturePhase = "began" | "changed" | "ended";
export type GestureDir = "left" | "right" | "up" | "down";
export interface Gesture {
  t: "gesture";
  kind: GestureKind;
  phase: GesturePhase;
  value?: number;
  fingers?: number;
  dir?: GestureDir;
}

export interface Action {
  t: "action";
  id: string;
}

export interface ReleaseAll {
  t: "release.all";
}

export type SignalMessage = Presence | Turn | Join | Sdp | Ice | Bye;
export const SIGNAL_TYPES = ["presence","turn","join","sdp","ice","bye"] as const;
export type ControlMessage = Hello | PairRegister | PairChallenge | PairResponse | PairOk | PairDenied | HostUpdate | HostUpdateState | DisplayRequest | VideoTransport | CaptureDetail | LatencyProbe | LatencyAck | LatencyReport | DisplayList | DisplayState | DisplayThumbsGet | DisplayThumbs | StreamKeyframe | ClientLog | Stats | Capabilities | ScreenshotNew | ScreenshotGet | AudioSet | FileSaved | FileError | ClipboardChanged | ClipboardSet | Cursor;
export const CONTROL_TYPES = ["hello","pair.register","pair.challenge","pair.response","pair.ok","pair.denied","host.update","host.update.state","display.request","video.transport","capture.detail","latency.probe","latency.ack","latency.report","display.list","display.state","display.thumbs.get","display.thumbs","stream.keyframe","client.log","stats","capabilities","screenshot.new","screenshot.get","audio.set","file.saved","file.error","clipboard.changed","clipboard.set","cursor"] as const;
export type InputMessage = PointerSync | Button | Key | TextInsert | Unlock | Shortcut | SysKey | Gesture | Action | ReleaseAll;
export const INPUT_TYPES = ["pointer.sync","button","key","text.insert","unlock","shortcut","sysKey","gesture","action","release.all"] as const;
export type MotionMessage = Move | MoveTo | Scroll;
export const MOTION_TYPES = ["move","moveTo","scroll"] as const;
