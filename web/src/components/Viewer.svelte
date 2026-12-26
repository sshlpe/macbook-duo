<script lang="ts">
  import { dropPassword, recallPassword, rememberPassword, TypedPassword } from "../lib/unlockpass";
  import { onDestroy, onMount, tick as flush, untrack } from "svelte";
  import { Session, type Phase, type Stats } from "../lib/session";
  import { displayName, savePairing, type Pairing } from "../lib/pairing";
  import type { MacDisplay } from "../lib/protocol.gen";
  import { measureLatency, videoSource, type FrameSource, type LatencyResult } from "../lib/latency";
  import { DirectVideoPlayer, directVideoSupported } from "../lib/directvideo";
  import { BENCH } from "../lib/bench";
  import { Pointer, clamp, type Zoom } from "../lib/pointer";
  import { trackpad } from "../lib/trackpad";
  import { touchscreen } from "../lib/touchscreen";
  import Cursor from "./Cursor.svelte";
  import MacKeyboard from "./MacKeyboard.svelte";
  import Icon from "./Icon.svelte";
  import { endWord } from "../lib/predict";
  import { haptic, hapticOn, setHaptic, setMacPlayback, setSound, soundOn, tick } from "../lib/feedback";
  import Palette from "./Palette.svelte";
  import HostUpdate from "./HostUpdate.svelte";
  import type { HostInfo, HostUpdateState } from "../lib/protocol.gen";
  import { Keyboard } from "../lib/keyboard";
  import { COMMANDS, COMMANDS_WIN, SWIPE3, SWIPE3_WIN } from "../lib/keys";
  import { detectMode, foldPosition, hasPosture, onModeChange, type Mode } from "../lib/layout";
  import { local, rectOf, setRotation, stageTransform, type Rotation } from "../lib/coords";

  let { pairing, onForget, onBack }: {
    pairing: Pairing;
    onForget: () => void;
    /** Volver a la lista de computadores (cierra la sesión). */
    onBack?: () => void;
  } = $props();

  let phase = $state<Phase>({ kind: "idle" });
  let stats = $state<Stats>({});
  let video = $state<HTMLVideoElement>();
  let audioEl = $state<HTMLAudioElement>();
  // Spike WebCodecs: video por el canal `video`, decodificado aquí y dibujado en un canvas (lib/directvideo.ts).
  let canvasEl = $state<HTMLCanvasElement>();
  let directOn = $state(directVideoSupported() && localStorage.getItem("videoDirect") !== "0"); // predeterminado desde 2026-12-20
  let player: DirectVideoPlayer | null = null;
  const DIRECT_MBPS = 20;
  function setDirect(on: boolean) {
    directOn = on && directVideoSupported();
    localStorage.setItem("videoDirect", directOn ? "1" : "0");
  }
  const srcW = () => (directOn ? player?.width ?? 0 : video?.videoWidth ?? 0);
  const srcH = () => (directOn ? player?.height ?? 0 : video?.videoHeight ?? 0);
  function frameSource(): FrameSource {
    if (!directOn) return videoSource(video!);
    const p = player;
    if (!p) throw new Error("Todavía no llega video del computador");
    return {
      width: () => p.width,
      image: () => canvasEl!,
      // El cuadro se dibujó en el canvas; se ve en el próximo refresco de pantalla (rAF), como el rVFC del <video>.
      subscribe(cb) {
        const prev = p.onFrame;
        p.onFrame = (c) => { prev(c); requestAnimationFrame((now) => cb(now)); };
        return () => { p.onFrame = prev; };
      },
    };
  }
  let screenEl = $state<HTMLDivElement>();
  let padEl = $state<HTMLDivElement>();
  let loupeEl = $state<HTMLCanvasElement>();
  let sheet = $state(false);
  // Versión de la app del Mac (pair.ok) y su actualización a distancia (HostUpdate.svelte).
  let hostInfo = $state<HostInfo | null>(null);
  let hostKnown = $state(false);
  /** El computador es un PC con Windows (de pair.ok, o lo que se guardó la última vez) y cómo se le dice en los textos. */
  const isWin = $derived((hostInfo?.platform ?? pairing.platform) === "windows");
  const kind = $derived(isWin ? "PC" : "Mac");
  /** Teclado elegido para este PC. El de Windows necesita un host que entienda raw (revisión 3). */
  let kbPref = $state(pairing.keyboard ?? "windows");
  const rawOk = $derived(isWin && (hostInfo?.rev ?? 0) >= 3);
  const winKb = $derived(rawOk && kbPref === "windows");
  $effect(() => kb?.setWin(winKb));
  function setKeyboard(k: "mac" | "windows") {
    kbPref = k;
    pairing.keyboard = k;
    savePairing(pairing).catch(() => {});
  }
  let hostUpd = $state<HostUpdateState | null>(null);
  let hostUpdateEl = $state<ReturnType<typeof HostUpdate>>();
  let session: Session;
  let pointer: Pointer;
  let kb = $state.raw<Keyboard>(null as unknown as Keyboard);
  let kbVersion = $state(0);

  // ---- modo (postura) y vista ----
  // Siempre apilada: la pantalla del Mac arriba y los controles abajo, como una laptop, en cualquier postura.
  // Controles: teclado + trackpad, o nada (pantalla completa; la pantalla táctil ya sirve de puntero).
  let mode = $state<Mode>(detectMode());
  for (const k of ["view", "view:laptop", "view:libro", "view:tablet", "view:compacto", "fullPointer", "kbShown"]) localStorage.removeItem(k);
  type Deck = "full" | "kbpad";
  let deck = $state<Deck>(localStorage.getItem("deck") === "full" ? "full" : "kbpad");
  $effect(() => localStorage.setItem("deck", deck));
  const kbShown = $derived(deck === "kbpad");
  /** Cómo se maneja el mouse: "touch" = clic donde toca la pantalla; "trackpad" = la pantalla mueve el cursor
   *  (relativo). */
  type ScreenInput = "touch" | "trackpad";
  const INPUTS: { id: ScreenInput; icon: string; name: string; short: string }[] = [
    { id: "touch", icon: "touch", name: "Pantalla táctil", short: "Clic donde toco" },
    { id: "trackpad", icon: "trackpad", name: "Pantalla como trackpad", short: "Como trackpad" },
  ];
  let screenInput = $state<ScreenInput>(INPUTS.find((i) => i.id === localStorage.getItem("screenInput"))?.id ?? "touch");
  const input = $derived(INPUTS.find((i) => i.id === screenInput)!);
  /** Nombre del modo recién elegido, un momento: el ícono solo no alcanza para saber cuál es. */
  let inputMsg = $state("");
  let inputMsgT: ReturnType<typeof setTimeout> | undefined;
  function nextInput() {
    setScreenInput(INPUTS[(INPUTS.indexOf(input) + 1) % INPUTS.length].id);
    inputMsg = input.name;
    clearTimeout(inputMsgT);
    inputMsgT = setTimeout(() => (inputMsg = ""), 1400);
  }
  /** Trackpad expandido: toma el lugar del teclado. No se guarda: al abrir la app siempre está el teclado. */
  let padBig = $state(false);
  function setScreenInput(v: ScreenInput) {
    if (v === screenInput) return;
    tick();
    screenInput = v;
    localStorage.setItem("screenInput", v);
  }

  // ---- pantalla del Mac (E4): virtual a la medida del área de video, o espejo de la real ----
  type DisplayPref = "virtual" | "mirror";
  let displayPref = $state<DisplayPref>((localStorage.getItem("display") as DisplayPref) ?? "virtual");
  /** Escala de la interfaz del Mac: 1 = la más chica (más espacio). El Mac tiene un mínimo (800×540 pt):
   *  en áreas chicas la escala real puede quedar por debajo de la pedida. */
  // Escala de la interfaz del Mac: puntos = píxeles del área / (2 × escala). 0.8 deja una densidad parecida a
  // la de una MacBook de 13" en el área de video del Duo abierto (~1250×710 pt).
  localStorage.removeItem("uiScale");
  /** El modo que vale: en Windows no hay pantalla virtual (necesita un driver), así que siempre es "tal cual". */
  const displayMode = $derived<DisplayPref>(isWin ? "mirror" : displayPref);
  let uiScale = $state(Number(localStorage.getItem("uiScale2")) || 0.8);
  /** Cerrado y en vertical, la interfaz se dibuja girada para usar el teléfono en horizontal. */
  let rotPref = $state<Rotation>((Number(localStorage.getItem("rot") ?? 90) as Rotation));
  $effect(() => { localStorage.setItem("display", displayPref); localStorage.setItem("uiScale2", String(uiScale)); localStorage.setItem("rot", String(rotPref)); });
  let displayState = $state<{ mode: string; w: number; h: number; id: number; replaces?: number } | null>(null);
  // Multipantalla: el teléfono toma un monitor del Mac. "A la medida": la virtual lo reemplaza (solo él la
  // espeja; los demás siguen extendidos con su escritorio). "Tal cual": se ve ese monitor sin cambiarle la forma.
  // El monitor y el modo se eligen por separado: cambiar de monitor no saca de la virtual.
  let macDisplays = $state<MacDisplay[]>([]);
  let displayTarget = $state<number>(Number(localStorage.getItem("displayTarget")) || 0);
  $effect(() => localStorage.setItem("displayTarget", String(displayTarget)));
  /** Monitor elegido: el guardado si sigue conectado, si no el principal. */
  const chosenMonitor = $derived(macDisplays.find((d) => d.id === displayTarget) ?? macDisplays.find((d) => d.main));
  /** El monitor que el teléfono tiene ahora (según el Mac); mientras no hay estado, el elegido. */
  const activeMonitor = $derived(displayState ? (displayState.mode === "virtual" ? displayState.replaces : displayState.id) ?? chosenMonitor?.id : chosenMonitor?.id);
  let screenPicker = $state(false);
  /** Miniaturas fijas de cada monitor (data URL), pedidas al abrir el selector; quedan las de la vez anterior. */
  let thumbs = $state<Record<number, string>>({});
  /** Los monitores de izquierda a derecha, como están en el escritorio: deslizar el carrusel es moverse entre ellos. */
  const orderedDisplays = $derived([...macDisplays].sort((a, b) => (a.frame?.x ?? 0) - (b.frame?.x ?? 0) || (a.frame?.y ?? 0) - (b.frame?.y ?? 0)));
  /** Dónde está un monitor respecto del principal. */
  function whereIs(d: MacDisplay): string {
    const m = macDisplays.find((x) => x.main);
    if (d.main || !m?.frame || !d.frame) return d.main ? "principal" : "";
    const dx = d.frame.x + d.frame.w / 2 - (m.frame.x + m.frame.w / 2), dy = d.frame.y + d.frame.h / 2 - (m.frame.y + m.frame.h / 2);
    return Math.abs(dx) >= Math.abs(dy) ? (dx < 0 ? "a la izquierda" : "a la derecha") : (dy < 0 ? "arriba" : "abajo");
  }
  /** Al abrir el selector, la tarjeta activa queda centrada. */
  function scrollIntoViewIf(el: HTMLElement, on: boolean) {
    if (on) requestAnimationFrame(() => el.scrollIntoView({ inline: "center", block: "nearest" }));
  }
  function openPicker() {
    tick();
    screenPicker = !screenPicker;
    if (screenPicker) session.requestThumbs();
  }
  // Prueba de latencia (lib/latency.ts).
  let lat = $state<{ done: number; total: number; result?: LatencyResult; error?: string } | null>(null);
  async function runLatency() {
    sheet = false;
    lat = { done: 0, total: 20 };
    try {
      const mode = displayState?.mode === "virtual" ? "a la medida" : (macDisplays.find((d) => d.id === displayState?.id)?.name ?? "tal cual");
      const result = await measureLatency(session, frameSource(), displayState?.w ?? 0, directOn ? `${mode} · directo` : mode, (done, total) => { if (lat) lat = { ...lat, done, total }; });
      lat = { done: 20, total: 20, result };
    } catch (e) {
      lat = { done: 0, total: 20, error: (e as Error).message };
    }
  }
  // Banco de pruebas (lib/bench.ts): lo que el script de safaridriver necesita manejar.
  if (BENCH) (window as unknown as { __duo: unknown }).__duo = {
    state: () => ({ phase: phase.kind, direct: directOn, frameW: srcW(), displayW: displayState?.w ?? 0, stats: $state.snapshot(stats), player: player?.peek() ?? null }),
    setDirect: (on: boolean) => setDirect(on),
    shortcut: (keys: string[]) => kb.shortcut(keys),
    zoom: (z: number) => (z <= 1 ? (zoom = { z: 1, px: 0, py: 0 }) : setZoom(z, 0, 0)),
    measure: (label: string) => measureLatency(session, frameSource(), displayState?.w ?? 0, label, () => {}),
    // Multipantalla (bench/multi.mjs).
    displays: () => ({ list: $state.snapshot(macDisplays), state: $state.snapshot(displayState), active: activeMonitor, thumbs: Object.keys(thumbs).map(Number) }),
    choose: (id: number) => chooseMonitor(id),
    mode: (p: DisplayPref) => chooseMode(p),
    uiScale: (v: number) => (uiScale = v),
    picker: () => openPicker(),
    disconnect: () => disconnect(),
  };
  /** Elige el monitor que toma el teléfono (sin cambiar de modo). Tocar el que ya está no hace nada. */
  function chooseMonitor(id: number) {
    tick();
    screenPicker = false;
    if (id !== activeMonitor) displayTarget = id;
  }
  function chooseMode(p: DisplayPref) {
    if (p === displayPref) return;
    tick();
    displayPref = p;
  }

  let vw = $state(innerWidth), vh = $state(innerHeight);
  /** Giro del escenario: solo en compacto con el teléfono en vertical (ver coords.ts). */
  const rotation = $derived<Rotation>(mode === "compacto" && vw < vh ? rotPref : 0);
  $effect.pre(() => setRotation(rotation));
  /** Medidas lógicas del escenario (intercambiadas si está girado). */
  const lw = $derived(rotation ? vh : vw), lh = $derived(rotation ? vw : vh);
  const landscape = $derived(lw > lh);

  // ---- teclado: el teclado Mac propio (K2); K3 paleta de atajos ----
  // El teclado del iPhone (K1) se quitó: iOS 26 lo dibuja mal en una web app instalada (franjas, ventana
  // corta) y en horizontal tapa todo. Queda MacRow.svelte por si se retoma.
  for (const k of ["kb:laptop", "kb:libro", "kb:tablet", "kb:compacto"]) localStorage.removeItem(k);
  let palette = $state(false);
  const k2Visible = $derived(kbShown);
  /** En horizontal con teclado + trackpad no cabe todo apilado: el trackpad va al lado de la pantalla, en
   *  el ancho que el video (limitado por el alto) deja libre. */
  const padBeside = $derived(landscape && k2Visible);
  /** Expandido, el trackpad va abajo también en horizontal, y el ancho del costado pasa al video. En "a la medida"
   *  eso cambia la forma de la pantalla virtual (el Mac reacomoda las ventanas); en vertical no cambia nada. */
  const sidePad = $derived(padBeside && !padBig);
  /** Ancho del trackpad al costado. En "a la medida" sale solo del viewport: la pantalla virtual toma la
   *  forma de lo que sobra. Antes la pantalla tomaba la proporción del Mac (displayState), que a su vez salía
   *  de medir la pantalla: un ciclo, y el trackpad quedaba de otro ancho según el camino (girar con el
   *  teclado puesto, ponerlo después, venir de pantalla completa). En espejo la proporción es la del monitor
   *  real, que no depende del layout, y el trackpad toma lo que deja el video. */
  const fitBeside = $derived(sidePad && displayMode === "mirror" && displayState != null);
  const padW = $derived(fitBeside ? null : Math.round(Math.max(150, Math.min(300, lw * 0.26))));
  /** En horizontal el teclado Mac va a su alto propio (más bajo que en vertical) y la pantalla toma el resto. */
  const kbH = $derived(landscape ? Math.max(28, Math.min(40, Math.round((lh - 60) * 0.42 / 5.2))) : undefined);

  /** Alto del trackpad expandido en horizontal: el del teclado al que reemplaza, menos el margen extra de abajo
   *  (.deck.big), para que el video no pierda alto. */
  const padBigH = $derived(kbH != null ? Math.round(kbH * 5.2) : null);

  /** Animación al expandir o achicar: una lámina igual al trackpad va del rectángulo viejo al nuevo, por encima
   *  de una copia del teclado (al expandir, el teclado real ya no está). El trackpad de verdad queda en su lugar
   *  final desde el principio, invisible, y ya recibe toques. */
  const MORPH_MS = 280;
  let morphing = $state(false);
  let ghostEl = $state<HTMLElement>();
  let kbwrapEl = $state<HTMLElement>();
  let morph: { anim?: Animation; copy?: HTMLElement } = {};
  function endMorph() {
    if (morph.anim) morph.anim.onfinish = null;
    morph.anim?.cancel();
    morph.copy?.remove();
    morph = {};
  }
  onDestroy(endMorph);
  async function togglePad() {
    tick();
    const at = (el: Element) => {
      const r = rectOf(el);
      return { left: `${r.left}px`, top: `${r.top}px`, width: `${r.width}px`, height: `${r.height}px` };
    };
    // Si se toca a mitad de camino, sigue desde donde va la lámina.
    const fromEl = morphing ? ghostEl : padEl;
    const from = fromEl && !matchMedia("(prefers-reduced-motion: reduce)").matches ? at(fromEl) : null;
    endMorph();
    let copy: HTMLElement | undefined;
    if (from && !padBig && kbwrapEl) {
      copy = kbwrapEl.cloneNode(true) as HTMLElement;
      copy.inert = true;
      copy.setAttribute("aria-hidden", "true");
      Object.assign(copy.style, at(kbwrapEl), { position: "absolute", zIndex: "2", pointerEvents: "none" });
    }
    padBig = !padBig;
    if (!from) { morphing = false; return; }
    morphing = true;
    if (copy) stageEl?.appendChild(copy);
    morph = { copy };
    await flush();
    if (!ghostEl || !padEl) { endMorph(); morphing = false; return; }
    const anim = ghostEl.animate([from, at(padEl)], { duration: MORPH_MS, easing: "cubic-bezier(.32, .72, 0, 1)", fill: "both" });
    morph.anim = anim;
    anim.onfinish = () => { morphing = false; void flush().then(() => { if (morph.anim === anim) endMorph(); }); };
  }

  function setDeck(d: Deck) { deck = d; }
  let keySound = $state(soundOn), keyHaptic = $state(hapticOn);

  // El teclado de iOS achica la vista visible (visualViewport), no la ventana: la app se ajusta a eso.
  let vvH = $state(visualViewport?.height ?? innerHeight);

  /** La bisagra del Duo está al centro exacto del viewport (medido en la fase 2: 475.5 de 951). La pantalla
   *  termina ahí, descontando la zona segura de arriba (o de la izquierda en libro). Los segmentos que
   *  informa Safari no sirven para esto: sus medidas se salen del viewport (diseno.md). */
  /** Alto real disponible: iOS a veces deja innerHeight achicado (p. ej. tras cerrar su teclado) y el
   *  layout quedaba ~100 px corto con una franja negra abajo. La vista visible sí vuelve a su tamaño. */
  /** 100lvh medido con un elemento sonda, solo como diagnóstico. En el Duo (iOS 26) la ventana de la PWA a
   *  veces queda ~82 px más corta que la pantalla (el alto de la barra de estado): lvh sigue marcando 951,
   *  pero lo que se dibuje por debajo de innerHeight no se ve. Por eso no entra en fullH. */
  let lvhH = $state(0);
  /** Alto de la zona segura de arriba (la barra de estado de iOS), medido con una sonda. */
  let safeTop = $state(0);
  /** La franja de la barra de estado se usa como barra propia (estado del Mac, sin botones) solo si es
   *  alta (≥ 70 px, como en el Duo, que deja ~82 px con la hora y el wifi a la derecha) y sin giro: en un
   *  iPhone normal (~59 px, hora a la izquierda) chocaría con la hora; ahí sigue la pastilla flotante. */
  const topbar = $derived(rotation === 0 && safeTop >= 70);
  /** Calidad de la conexión por la ida y vuelta de red: colorea el punto de estado. */
  const quality = $derived(stats.rttMs == null ? "good" : stats.rttMs <= 60 ? "good" : stats.rttMs <= 140 ? "fair" : "poor");
  const fullH = $derived(Math.max(vh, vvH));
  /** Pliegue medido por los segmentos (laptop: y, libro: x); si no hay, la mitad del viewport. */
  let foldAt = $state<number | null>(foldPosition(detectMode()));
  /** En espejo y sin bisagra que respetar, la pantalla toma el tamaño que pide la proporción del Mac para
   *  ocupar todo el ancho (o todo el alto en libro), sin bordes negros; hasta el 62 % del escenario. En
   *  "a la medida" no: la pantalla virtual toma la forma del área, y depender de ella haría un ciclo. */
  const natural = $derived.by(() => {
    if (displayMode !== "mirror" || !displayState || foldAt != null) return null;
    const a = displayState.w / displayState.h;
    return Math.min(lw / a, fullH * 0.62);
  });
  /** Base de la zona de la pantalla. Con el teclado Mac en horizontal no se fija: el teclado toma su alto y
   *  la pantalla el resto. En libro la bisagra es vertical y no corta la vista apilada. */
  const screenBasis = $derived(
    deck === "full" ? "100%"
    : landscape && k2Visible ? "0px"
    : natural != null ? `${natural}px`
    : landscape ? `${Math.round(lh * 0.6)}px`
    : `calc(${foldAt ?? fullH / 2}px - env(safe-area-inset-top))`,
  );

  // ---- cursor, anillo de toque y lupa ----
  let cursor = $state({ x: 0.5, y: 0.5, shape: "arrow", visible: false });
  let content = $state({ x: 0, y: 0, w: 0, h: 0 }); // rect del video dentro de .screen
  let rings = $state<{ id: number; x: number; y: number }[]>([]);
  /** Clic hecho desde el trackpad: un anillo donde está el cursor confirma que se apretó (con el dedo en la
   *  pantalla ya hay anillo bajo el dedo). */
  function clickRing() {
    if (pointer.lastKind !== "relative" || !content.w) return;
    const id = ++ringSeq;
    const x = content.x + pointer.x * content.w * zoom.z - zoom.px, y = content.y + pointer.y * content.h * zoom.z - zoom.py;
    rings = [...rings, { id, x, y }];
    setTimeout(() => (rings = rings.filter((r) => r.id !== id)), 450);
  }
  let ringSeq = 1_000_000;
  let loupeAt = $state<{ x: number; y: number } | null>(null);
  let ringId = 0;
  /** Zoom local: z ≥ 1 y desplazamiento (px, py) del contenido ampliado, en px CSS. */
  let zoom = $state({ z: 1, px: 0, py: 0 });

  function setZoom(z: number, px: number, py: number) {
    z = clamp(z, 1, 5);
    zoom = { z, px: clamp(px, 0, content.w * (z - 1)), py: clamp(py, 0, content.h * (z - 1)) };
  }

  /** Mantiene el cursor dentro de la vista ampliada (como el Zoom de accesibilidad de macOS). */
  function follow() {
    if (zoom.z <= 1 || !content.w) return;
    const m = 0.1;
    const x = cursor.x * content.w * zoom.z - zoom.px, y = cursor.y * content.h * zoom.z - zoom.py;
    let { px, py } = zoom;
    if (x < content.w * m) px -= content.w * m - x;
    if (x > content.w * (1 - m)) px += x - content.w * (1 - m);
    if (y < content.h * m) py -= content.h * m - y;
    if (y > content.h * (1 - m)) py += y - content.h * (1 - m);
    if (px !== zoom.px || py !== zoom.py) setZoom(zoom.z, px, py);
  }

  const zoomer: Zoom = {
    pinch(factor, cx, cy, dx = 0, dy = 0) {
      if (!screenEl || !content.w) return;
      const r = rectOf(screenEl);
      // Punto fijo: el de los dedos, o el cursor si se pellizca en el trackpad.
      const ax = cx != null ? cx - r.left - content.x : cursor.x * content.w * zoom.z - zoom.px;
      const ay = cy != null ? cy - r.top - content.y : cursor.y * content.h * zoom.z - zoom.py;
      const lx = (ax + zoom.px) / zoom.z, ly = (ay + zoom.py) / zoom.z;
      const z = clamp(zoom.z * factor, 1, 5);
      setZoom(z, lx * z - ax - dx, ly * z - ay - dy);
    },
    pan(dx, dy) { if (zoom.z > 1) setZoom(zoom.z, zoom.px - dx, zoom.py - dy); },
    end() { if (zoom.z < 1.08) zoom = { z: 1, px: 0, py: 0 }; },
    level: () => zoom.z,
  };

  function measure() {
    const vw = srcW(), vh = srcH();
    if (!screenEl || !vw) return;
    const r = rectOf(screenEl);
    const s = Math.min(r.width / vw, r.height / vh);
    const w = vw * s, h = vh * s;
    content = { x: (r.width - w) / 2, y: (r.height - h) / 2, w, h };
  }

  const view = {
    map(cx: number, cy: number) {
      if (!screenEl || !content.w) return null;
      const r = rectOf(screenEl);
      const x = (cx - r.left - content.x + zoom.px) / (content.w * zoom.z);
      const y = (cy - r.top - content.y + zoom.py) / (content.h * zoom.z);
      return x < 0 || y < 0 || x > 1 || y > 1 ? null : { x, y };
    },
    ptPerPx: () => (content.w ? pointer.pt.w / (content.w * zoom.z) : 1),
    zoom: zoomer,
    loupe(at: { x: number; y: number } | null) {
      if (!at || !screenEl) { loupeAt = null; return; }
      const r = rectOf(screenEl);
      loupeAt = { x: at.x - r.left, y: at.y - r.top };
    },
    ring(cx: number, cy: number) {
      if (!screenEl) return;
      const r = rectOf(screenEl);
      const id = ++ringId;
      rings = [...rings, { id, x: cx - r.left, y: cy - r.top }];
      setTimeout(() => (rings = rings.filter((x) => x.id !== id)), 450);
    },
  };

  // Lupa: dibuja la zona bajo el dedo a 2× mientras está activa.
  const LOUPE = 132, ZOOM = 2;
  const loupeOn = $derived(loupeAt !== null);
  $effect(() => {
    const img = directOn ? canvasEl : video;
    if (!loupeOn || !loupeEl || !img) return;
    const ctx = loupeEl.getContext("2d")!;
    let raf = 0;
    const draw = () => {
      if (loupeAt && srcW() && content.w) {
        const s = (content.w * zoom.z) / srcW();   // px CSS por px de video, con el zoom actual
        const vx = (loupeAt.x - content.x + zoom.px) / s, vy = (loupeAt.y - content.y + zoom.py) / s;
        const src = LOUPE / ZOOM / s;
        ctx.clearRect(0, 0, loupeEl!.width, loupeEl!.height);
        ctx.drawImage(img, vx - src / 2, vy - src / 2, src, src, 0, 0, loupeEl!.width, loupeEl!.height);
      }
      raf = requestAnimationFrame(draw);
    };
    draw();
    return () => cancelAnimationFrame(raf);
  });

  // ---- sesión ----
  onMount(() => {
    session = new Session(pairing);
    pointer = new Pointer(session);
    kb = new Keyboard(session);
    kb.onChange = () => (kbVersion = kb.version);
    session.onClipboard = (t) => { if (t !== macClip) { macClip = t; clipNew = true; } };
    let pending = false;
    pointer.onButton = (_b, down) => { if (down) { endWord(); clickRing(); tick(); haptic(); } }; // el clic pudo mover el cursor
    pointer.onChange = () => {
      if (pending) return;
      pending = true;
      requestAnimationFrame(() => {
        pending = false;
        cursor = { x: pointer.x, y: pointer.y, shape: pointer.shape, visible: true };
        if (pointer.lastKind !== "absolute") follow();
      });
    };
    session.onPhase = (p) => (phase = p);
    session.onHost = (h) => { hostInfo = h; hostKnown = true; hostUpd = null; };
    session.onHostUpdate = (s) => (hostUpd = s);
    session.onStats = (s) => (stats = s);
    session.onInput = (m) => typing.feed(m, locked);
    session.onDisplay = (d) => { pointer.display(d); displayState = { mode: d.mode, w: d.pt.w, h: d.pt.h, id: d.displayId, replaces: d.replaces }; };
    session.onDisplays = (d) => (macDisplays = d);
    session.onThumbs = (t) => (thumbs = { ...thumbs, ...Object.fromEntries(t.map((x) => [x.id, `data:image/jpeg;base64,${x.jpeg}`])) });
    session.onCursor = (c) => pointer.remote(c);
    session.onStream = (s) => {
      if (!video) return;
      video.srcObject = s;
      if (s) video.play().catch(() => {});
      if (!s) cursor = { ...cursor, visible: false };
    };
    session.onAudio = (s) => {
      if (!audioEl) return;
      audioEl.srcObject = s;
      // Reconexión con el sonido ya activo: si iOS no deja seguir con sonido, queda apagado hasta otro toque.
      if (s && soundLive) audioEl.play().catch(() => { soundLive = false; setMacPlayback(false); session.setAudio(false); });
    };
    session.start();

    const onResize = () => { vw = innerWidth; vh = innerHeight; requestAnimationFrame(measure); };
    // Al doblar o desplegar, la vista sigue a la postura (layout.ts espera a que se estabilice).
    const offMode = onModeChange((m) => {
      vw = innerWidth; vh = innerHeight; vvH = visualViewport?.height ?? innerHeight;
      foldAt = foldPosition(m);
      if (m !== mode) { mode = m; zoom = { z: 1, px: 0, py: 0 }; }
    });
    const onHide = () => { if (document.visibilityState === "hidden" && phase.kind === "connected") { pointer.releaseAll(); kb.releaseAll(); } };
    // En la PWA, innerHeight puede achicarse mientras el teclado de iOS está abierto y no volver a avisar al
    // cerrarse: se vuelve a leer cada vez que cambia la vista visible y el teclado no está.
    const onVV = () => {
      vvH = visualViewport!.height;
      vw = innerWidth; vh = innerHeight;
      requestAnimationFrame(measure);
    };
    visualViewport?.addEventListener("resize", onVV);
    visualViewport?.addEventListener("scroll", onVV);
    addEventListener("resize", onResize);
    document.addEventListener("visibilitychange", onHide);
    return () => { visualViewport?.removeEventListener("resize", onVV); visualViewport?.removeEventListener("scroll", onVV); offMode(); removeEventListener("resize", onResize); document.removeEventListener("visibilitychange", onHide); };
  });
  onDestroy(() => session?.stop());

  // ---- fila de atajos sobre el teclado (reemplaza la barra "⌘ Atajos") ----
  const commands = $derived(winKb ? COMMANDS_WIN : COMMANDS);
  const shortcutRow = $derived([
    winKb ? { id: "start", label: "Inicio" } : { id: "spotlight", label: "Buscar" },
    { id: "mission", label: "Ventanas" }, { id: "app-switch", label: "Apps" },
    { id: "undo", label: "Deshacer" }, { id: "redo", label: "Rehacer" },
  ].map((s) => ({ ...s, cmd: commands.find((c) => c.id === s.id)! })));
  function runShortcut(keys: string[]) { tick(); haptic(); kb.shortcut(keys); }

  // ---- portapapeles (E5) ----
  // Lo que se copia en el Mac llega solo y marca el botón; pasarlo al iPhone necesita un toque, porque Safari
  // solo deja escribir en el portapapeles dentro de un gesto. Leer el del iPhone muestra el globo "Pegar" de iOS.
  let macClip = $state("");
  let clipNew = $state(false);
  let clipOpen = $state(false);
  let clipMsg = $state("");
  function openClip() { tick(); clipOpen = !clipOpen; clipNew = false; clipMsg = ""; }
  async function copyToPhone() {
    try { await navigator.clipboard.writeText(macClip); clipMsg = "Copiado en el iPhone"; }
    catch { clipMsg = "iOS no dejó copiar: intenta de nuevo"; }
  }
  async function pasteToMac(paste: boolean) {
    try {
      const text = await navigator.clipboard.readText();
      if (!text) { clipMsg = "El portapapeles del iPhone no tiene texto"; return; }
      session.setClipboard(text, paste);
      clipMsg = `${paste ? "Pegado" : "Copiado"} en el ${kind}`;
      if (paste) setTimeout(() => (clipOpen = false), 600);
    } catch { clipMsg = "iOS no dejó leer el portapapeles"; }
  }

  // ---- sonido del Mac (E6) ----
  // iOS solo deja reproducir con sonido dentro de un toque: se activa en ajustes y, al reabrir la app, con el
  // primer toque en la pantalla. Hasta entonces el video sigue mudo y el Mac no manda audio.
  let macSound = $state(localStorage.getItem("macAudio") === "1");
  let soundLive = false;
  function unmute() {
    if (!macSound || soundLive || !audioEl?.srcObject || !connected) return;
    soundLive = true; // ya: el touchend y el click del mismo toque no deben pedirlo dos veces
    setMacPlayback(true);
    session.setAudio(true);
    audioEl.play().catch(() => { soundLive = false; setMacPlayback(false); session.setAudio(false); });
  }
  function setMacSound(on: boolean) {
    macSound = on;
    localStorage.setItem("macAudio", on ? "1" : "0");
    if (on) { unmute(); return; }
    soundLive = false;
    audioEl?.pause();
    setMacPlayback(false);
    session.setAudio(false);
  }
  $effect(() => {
    const h = () => unmute();
    document.addEventListener("touchend", h, true);
    document.addEventListener("click", h, true);
    return () => { document.removeEventListener("touchend", h, true); document.removeEventListener("click", h, true); };
  });

  // ---- archivos al Mac (E5): el selector de iOS (Fotos, cámara, Archivos) → ~/Downloads ----
  let fileInput = $state<HTMLInputElement>();
  let upload = $state<{ text: string; pct?: number; error?: boolean } | null>(null);
  let uploadHide: ReturnType<typeof setTimeout> | undefined;
  function pickFiles() { tick(); fileInput?.click(); }
  async function sendFiles(list: FileList | null) {
    const files = [...(list ?? [])];
    if (fileInput) fileInput.value = ""; // permite volver a elegir el mismo archivo
    if (!files.length) return;
    clearTimeout(uploadHide);
    const total = files.reduce((a, f) => a + f.size, 0);
    let done = 0;
    const saved: string[] = [];
    try {
      for (const [i, f] of files.entries()) {
        const label = files.length > 1 ? `${i + 1} de ${files.length}: ${f.name}` : f.name;
        upload = { text: `Subiendo ${label}`, pct: total ? (done / total) * 100 : 0 };
        saved.push(await session.sendFile(f, (sent) => {
          upload = { text: `Subiendo ${label}`, pct: total ? ((done + Math.min(sent, f.size)) / total) * 100 : 100 };
        }));
        done += f.size;
      }
      upload = { text: saved.length > 1 ? `${saved.length} archivos en Descargas del ${kind}` : `En Descargas del ${kind}: ${saved[0]}` };
    } catch (e) {
      upload = { text: `No se pudo subir${saved.length ? ` (${saved.length} sí llegaron)` : ""}: ${(e as Error).message}`, error: true };
    }
    uploadHide = setTimeout(() => (upload = null), 4000);
  }

  // ---- display.request: la pantalla del Mac con la forma del área de video ----
  // Se mide el área *nominal* (la pantalla con el teclado a la vista), no la del momento: abrir el teclado de
  // iOS o esconder el teclado no debe reacomodar las ventanas del Mac.
  let stageEl = $state<HTMLDivElement>();
  let lastDisplayKey = "";
  let lastChoice = "";
  let lastPx: { w: number; h: number } | null = null;
  $effect(() => { if (phase.kind !== "connected") lastDisplayKey = ""; });
  $effect(() => {
    void lw; void lh; void rotation; void screenBasis;
    // Con un solo monitor no se manda: el Mac usa la principal.
    const target = macDisplays.length > 1 ? chosenMonitor?.id : undefined;
    const req = { mode: displayMode, uiScale, target, connected: phase.kind === "connected" };
    // Con el teclado escondido se mide igual, pero solo si aún no se pidió nada en esta conexión (p. ej. se
    // reconectó en pantalla completa): si no, el Mac se quedaba en la pantalla real a 2940×1912. Cambiar de
    // pantalla (modo o monitor) sí se manda, con el área medida la última vez.
    const choice = `${req.mode}:${target ?? ""}@${req.uiScale}`;
    if (req.connected && !kbShown && lastPx && choice !== lastChoice) {
      lastChoice = choice;
      lastDisplayKey = `${choice}:${lastPx.w}x${lastPx.h}`;
      session.requestDisplay({ mode: req.mode, px: lastPx, uiScale: req.uiScale, target });
      return;
    }
    if (!req.connected || !stageEl || !screenEl || (!kbShown && lastDisplayKey !== "")) return;
    const t = setTimeout(() => {
      const { width: w, height: h } = rectOf(screenEl!);
      if (w < 100 || h < 100) return;
      const dpr = devicePixelRatio || 2;
      const px = { w: Math.round(w * dpr), h: Math.round(h * dpr) };
      const key = `${choice}:${px.w}x${px.h}`;
      if (key === lastDisplayKey) return;
      lastDisplayKey = key;
      lastChoice = choice;
      lastPx = px;
      session.requestDisplay({ mode: req.mode, px, uiScale: req.uiScale, target });
    }, 250);
    return () => clearTimeout(t);
  });

  // Video directo: un decoder por conexión. Al apagarlo, el Mac vuelve a la pista de WebRTC.
  $effect(() => {
    if (!directOn || !canvasEl || !connected) return;
    const p = new DirectVideoPlayer(canvasEl, () => session.requestKeyframe());
    p.onResize = measure;
    player = p;
    session.onVideoChunk = (d) => p.push(d);
    session.directStats = () => p.stats();
    session.setVideoTransport("direct", DIRECT_MBPS);
    return () => {
      p.close();
      player = null;
      session.onVideoChunk = () => {};
      session.directStats = null;
      session.setVideoTransport("webrtc", DIRECT_MBPS);
      measure();
    };
  });

  // Zoom nítido (solo video directo): con zoom ≥ 1,3× y el dedo quieto 300 ms, el Mac captura a su resolución
  // completa (Retina, ~23 % más detalle); al volver a 1×, a los píxeles del teléfono. La pantalla del Mac no
  // cambia, solo los píxeles del video. Cuesta ~5 ms y ~25 % más de datos mientras dura (banco, 2026-12-20).
  let detailSent = false;
  $effect(() => { if (!connected) detailSent = false; });
  $effect(() => {
    const want = connected && directOn && zoom.z >= 1.3;
    if (want === detailSent) return;
    const t = setTimeout(() => { detailSent = want; session.setCaptureDetail(want); }, 300);
    return () => clearTimeout(t);
  });

  // Medir el video cuando cambia el layout o llega el primer cuadro.
  $effect(() => {
    void kbShown; void screenBasis; void landscape; void vvH;
    if (!screenEl) return;
    const ro = new ResizeObserver(measure);
    ro.observe(screenEl);
    return () => ro.disconnect();
  });

  // Brillo bajo cada dedo en el trackpad: solo visual, con sus propios listeners pasivos (trackpad.ts no se
  // toca). Con la captura de puntero que pone trackpad.ts, los eventos siguen llegando a este mismo elemento.
  let glows = $state<{ id: number; x: number; y: number; on: boolean }[]>([]);
  $effect(() => {
    const el = padEl;
    if (!el) return;
    const at = (e: PointerEvent) => { const p = local(e.clientX, e.clientY), r = rectOf(el); return { x: p.x - r.left, y: p.y - r.top }; };
    const down = (e: PointerEvent) => { glows = [...glows.filter((g) => g.id !== e.pointerId), { id: e.pointerId, ...at(e), on: true }]; };
    const move = (e: PointerEvent) => {
      const i = glows.findIndex((g) => g.id === e.pointerId && g.on);
      if (i >= 0) glows[i] = { ...glows[i], ...at(e) };
    };
    const up = (e: PointerEvent) => {
      const g = glows.find((g) => g.id === e.pointerId && g.on);
      if (!g) return;
      g.on = false; // se apaga con transición y después se quita
      setTimeout(() => (glows = glows.filter((x) => x.id !== e.pointerId || x.on)), 260);
    };
    const opts = { passive: true };
    el.addEventListener("pointerdown", down, opts);
    el.addEventListener("pointermove", move, opts);
    for (const t of ["pointerup", "pointercancel", "lostpointercapture"] as const) el.addEventListener(t, up, opts);
    return () => {
      el.removeEventListener("pointerdown", down);
      el.removeEventListener("pointermove", move);
      for (const t of ["pointerup", "pointercancel", "lostpointercapture"] as const) el.removeEventListener(t, up);
      glows = [];
    };
  });

  const swipe3 = (dir: keyof typeof SWIPE3) => (rawOk ? kb.shortcut(SWIPE3_WIN[dir], true) : kb.shortcut(SWIPE3[dir]));
  // Gestos: la pantalla es táctil o trackpad (screenInput); el área inferior, siempre trackpad.
  $effect(() => {
    if (phase.kind !== "connected" || !screenEl) return;
    const scr = problem ? null : screenEl; // con el aviso encima, los toques son para sus botones
    const offs: (() => void)[] = [];
    // Sobre la pantalla el trackpad sí lleva zoom: es la única forma de ampliar la vista en ese modo.
    if (scr) offs.push(screenInput === "trackpad"
      ? trackpad(scr, pointer, { swipe3, zoom: zoomer })
      : touchscreen(scr, pointer, { ...view, swipe3 }));
    if (padEl) offs.push(trackpad(padEl, pointer, { swipe3 })); // sin zoom: en el trackpad un pellizco se confundía con el scroll
    // Sin esto iOS puede seleccionar texto o abrir la lupa del sistema al mantener el dedo.
    const noDefault = (e: TouchEvent) => e.preventDefault();
    for (const el of [scr, padEl]) el?.addEventListener("touchstart", noDefault, { passive: false });
    offs.push(() => { for (const el of [scr, padEl]) el?.removeEventListener("touchstart", noDefault); });
    return () => offs.forEach((f) => f());
  });

  function retry() { session.stop(); session.start(); }
  /** Desconectar es terminar con este computador: vuelve a la lista. */
  function disconnect() { sheet = false; session.stop(); onBack?.(); }
  async function forget() { session.stop(); onForget(); }

  const labels: Record<string, string> = $derived({
    idle: "Desconectado",
    signaling: "Conectando con el servidor…",
    "waiting-host": `Esperando al ${kind}. ¿Está abierta la app Tinybook?`,
    negotiating: `Conectando con el ${kind}…`,
    authenticating: "Verificando este dispositivo…",
  });
  const denied: Record<string, string> = $derived({
    "bad-code": `El código de emparejamiento venció o ya se usó. Genera uno nuevo en el ${kind}.`,
    "unknown-device": `Este ${kind} ya no reconoce este dispositivo (¿lo revocaste?). Empareja de nuevo.`,
    "bad-signature": "La firma de este dispositivo no es válida. Empareja de nuevo.",
    fingerprint: "La conexión no pasó la verificación de seguridad.",
    version: `La app del ${kind} y la del teléfono no son de la misma versión. Actualiza ambas.`,
    timeout: `El ${kind} cortó porque la verificación tardó demasiado.`,
  });
  const connected = $derived(phase.kind === "connected");
  const MODE_NAMES: Record<Mode, string> = { laptop: "laptop", libro: "libro", tablet: "tablet", compacto: "compacto" };
  const message = $derived(
    phase.kind === "denied" ? denied[phase.reason] ?? `El ${kind} rechazó la conexión.`
    : phase.kind === "error" ? phase.message
    : labels[phase.kind] ?? "",
  );
  // El PC sigue conectado pero no tiene imagen que mandar (host.stats.problem): se explica en vez de quedar en negro.
  const TSCON = 'powershell -Command "tscon (Get-Process -Id $PID).SessionId /dest:console"';
  const problem = $derived(connected ? stats.tx?.problem : undefined);
  // Desbloquear el computador (Mac, o Windows en modo VPS). El host avisa que está en la pantalla de contraseña y solo
  // ahí la escribe. Con la contraseña guardada se hace solo, una vez por entrada: la huella ya se puso al elegirlo.
  const lockState = $derived(connected && stats.tx ? !!stats.tx.locked : undefined); // undefined: todavía no se sabe
  const locked = $derived(lockState === true);
  let passOpen = $state(false), passMsg = $state(""), passText = $state("");
  let unlocking = $state(false);
  let hasPass = $state(!!pairing.pass);
  let offer = $state<string | null>(null); // la contraseña que acaba de funcionar, mientras se pregunta si guardarla
  let unlockT: ReturnType<typeof setTimeout> | undefined;
  let typed: string | null = null; // escrita en el formulario
  let unreadable = false;
  let wasLocked: boolean | undefined;
  const typing = new TypedPassword();

  async function useSaved(): Promise<boolean> {
    const pw = await recallPassword(pairing);
    unreadable = !!pairing.pass && !pw;
    if (!pw || !locked) return false;
    sendPassword(pw, true);
    return true;
  }
  async function unlockNow() {
    tick();
    passMsg = "";
    if (!hasPass || unreadable) { passOpen = true; return; } // en el mismo toque, para que salga el teclado
    if (!(await useSaved()) && locked) passOpen = true;
  }
  const focusNow = (el: HTMLInputElement) => el.focus();
  function submitPassword(e: SubmitEvent) {
    e.preventDefault();
    if (!passText) return;
    typed = passText;
    passText = "";
    passOpen = false;
    sendPassword(typed, false);
  }
  function sendPassword(password: string, saved: boolean) {
    unlocking = true;
    session.sendInput({ t: "unlock", password });
    clearTimeout(unlockT);
    unlockT = setTimeout(() => {
      unlocking = false;
      typed = null;
      if (!locked) return;
      // Una guardada que falla se borra: reintentarla en cada entrada podría bloquear la cuenta.
      if (saved) { hasPass = false; void dropPassword(pairing); }
      passMsg = saved ? "La contraseña guardada no funcionó, así que la borré. Escríbela de nuevo."
        : "No se desbloqueó. Revisa la contraseña antes de reintentar: tras varios intentos fallidos, el computador puede hacerte esperar o bloquear la cuenta.";
      passOpen = true;
    }, 12000);
  }
  function lockChanged(now: boolean) {
    const before = wasLocked;
    wasLocked = now;
    if (now) {
      typing.begin();
      // Solo si ya estaba bloqueado al entrar: si se bloquea después, fue a propósito.
      if (before === undefined && pairing.pass) void useSaved();
      return;
    }
    passOpen = false;
    passText = "";
    unlocking = false;
    clearTimeout(unlockT);
    const good = typing.take() ?? typed;
    typed = null;
    if (before && good && !pairing.noPass && (!pairing.pass || unreadable)) offer = good;
  }
  $effect(() => { const l = lockState; if (l !== undefined) untrack(() => { if (l !== wasLocked) lockChanged(l); }); });
  $effect(() => { if (kb) kb.secret = locked; });
  $effect(() => () => clearTimeout(unlockT));
  async function saveOffer() {
    const pw = offer;
    offer = null;
    if (!pw) return;
    try { await rememberPassword(pairing, pw); hasPass = true; unreadable = false; } catch { hasPass = !!pairing.pass; }
  }
  function neverOffer() { offer = null; pairing.noPass = true; savePairing(pairing).catch(() => {}); }
  function forgetPass() { hasPass = false; dropPassword(pairing).catch(() => {}); }

  let tsconMsg = $state("Copiar el comando");
  let tsconShown = $state(false); // si no se pudo copiar, se muestra para copiarlo a mano
  async function copyTscon() {
    try { await navigator.clipboard.writeText(TSCON); tsconMsg = "Copiado"; }
    catch { tsconShown = true; return; }
    setTimeout(() => (tsconMsg = "Copiar el comando"), 2000);
  }
</script>

{#snippet displayOptions()}
  <button class:on={displayPref === "virtual"} onclick={() => chooseMode("virtual")}>A la medida</button>
  <button class:on={displayPref === "mirror"} onclick={() => chooseMode("mirror")}>Tal cual</button>
{/snippet}

<!-- El botón va encima del trackpad pero fuera de su elemento: ahí dentro los toques son del trackpad, que anula el clic. -->
{#snippet padArea()}
  <div class="pad" class:hidden={morphing} bind:this={padEl}>{#each glows as g (g.id)}<span class="glow" class:on={g.on} style:left="{g.x}px" style:top="{g.y}px"></span>{/each}</div>
  <button class="pad-size" class:hidden={morphing} onclick={togglePad}
    aria-label={padBig ? "Achicar el trackpad y mostrar el teclado" : "Expandir el trackpad"}><Icon name={padBig ? "shrink" : "grow"} size={15} /></button>
{/snippet}

<div class="stage split" bind:this={stageEl} class:kb-land={landscape && k2Visible}
  class:rot-cw={rotation === 90} class:rot-ccw={rotation === -90}
  style:width={rotation ? `${vh}px` : null} style:height={rotation ? `${vw}px` : `${fullH}px`}
  style:right={rotation ? "auto" : null} style:bottom="auto"
  style:top="0px" style:transform={stageTransform(rotation, vw, vh)}>
  <div class="lvh-probe" bind:clientHeight={lvhH} aria-hidden="true"></div>
  <div class="safe-probe" bind:clientHeight={safeTop} aria-hidden="true"></div>
  <div class="main" class:beside={sidePad} style:flex-basis={screenBasis}>
  <div class="screen" bind:this={screenEl} class:fit={fitBeside}
    style:aspect-ratio={fitBeside && displayState ? `${displayState.w} / ${displayState.h}` : null}>
    <div class="surface" style:left="{content.x}px" style:top="{content.y}px" style:width="{content.w}px" style:height="{content.h}px"
      style:transform="translate({-zoom.px}px, {-zoom.py}px) scale({zoom.z})">
      <!-- svelte-ignore a11y_media_has_caption -->
      <audio bind:this={audioEl} playsinline></audio>
      <video bind:this={video} playsinline muted autoplay class:visible={connected && !directOn} onloadedmetadata={measure} onresize={measure}></video>
      <canvas bind:this={canvasEl} class="direct" class:visible={connected && directOn}></canvas>
    </div>

    {#if connected && cursor.visible && content.w}
      <Cursor x={content.x + cursor.x * content.w * zoom.z - zoom.px} y={content.y + cursor.y * content.h * zoom.z - zoom.py} shape={cursor.shape}
        scale={clamp((content.w * zoom.z) / pointer.pt.w, 0.5, 1.6)} />
    {/if}
    {#if zoom.z > 1}
      <button class="zoom-badge" onpointerdown={(e) => e.stopPropagation()} onclick={() => (zoom = { z: 1, px: 0, py: 0 })}>
        {zoom.z.toFixed(1)}× · Restablecer
      </button>
    {/if}
    {#each rings as r (r.id)}<div class="ring" style:left="{r.x}px" style:top="{r.y}px"></div>{/each}
    <canvas bind:this={loupeEl} class="loupe" class:on={loupeAt} width={LOUPE * 3} height={LOUPE * 3}
      style:left="{(loupeAt?.x ?? 0) - LOUPE / 2}px" style:top="{Math.max((loupeAt?.y ?? 0) - LOUPE - 36, 4)}px"></canvas>

    {#if problem}
      <div class="status problem">
        {#if problem === "no-display"}
          <p><strong>Este {kind} no tiene una pantalla activa</strong></p>
          <p>Suele pasar al cerrar Windows App. Entra con ella y, en vez de cerrarla, ejecuta el comando como administrador. Ojo: el escritorio queda sin bloquear.</p>
          {#if tsconShown}<code>{TSCON}</code>{/if}
        {:else if problem === "blocked"}
          <p><strong>Windows no deja mostrar esta pantalla</strong></p>
          <p>El {kind} está bloqueado o pide permiso de administrador. Hay que responder en el {kind} mismo o por Escritorio remoto.</p>
        {:else}
          <p><strong>El {kind} no logra capturar su pantalla</strong></p>
          <p>Sigue intentando. Si no vuelve, el motivo está en el registro de Tinybook en el {kind}.</p>
        {/if}
        <div class="acts">
          {#if problem === "no-display" && !tsconShown}<button class="primary" onclick={copyTscon}>{tsconMsg}</button>{/if}
          {#if onBack}<button onclick={() => onBack?.()}>Tus computadores</button>{/if}
        </div>
      </div>
    {/if}
    {#if !connected}
      <div class="status">
        {#if phase.kind !== "denied" && phase.kind !== "error" && phase.kind !== "idle"}<div class="spinner"></div>{/if}
        <p>{message}</p>
        <p class="host">{displayName(pairing)}</p>
        {#if phase.kind === "denied" && (phase.reason === "unknown-device" || phase.reason === "bad-code" || phase.reason === "bad-signature")}
          <button class="primary" onclick={forget}>Emparejar de nuevo</button>
        {:else if phase.kind === "denied" || phase.kind === "error" || phase.kind === "idle"}
          <button class="primary" onclick={retry}>Reintentar</button>
        {/if}
        <!-- También mientras espera: si el computador está apagado, la salida no puede depender de Ajustes. -->
        {#if onBack}<button onclick={() => onBack?.()}>Tus computadores</button>{/if}
      </div>
    {/if}
  </div>
  {#if locked && !problem && !passOpen}
    <button class="unlock" disabled={unlocking} onclick={unlockNow}><Icon name="lock" size={16} />{unlocking ? "Desbloqueando…" : "Desbloquear"}</button>
  {/if}
  {#if connected && sidePad}<div class="padbox pad-beside" style:flex={padW != null ? `0 0 ${padW}px` : null}>{@render padArea()}</div>{/if}
  </div>

  {#if connected && deck !== "full"}
    <div class="deck" class:big={padBig}>
      <div class="kbar" class:tight={padBig && !landscape}>
        <button class="sk esc" onclick={() => runShortcut(["Escape"])}>esc</button>
        {#each shortcutRow as s (s.id)}
          <button class="sk" onclick={() => runShortcut(s.cmd.keys)} aria-label={s.cmd.title}><Icon name={s.cmd.icon} size={14} /><span>{s.label}</span></button>
        {/each}
        <button class="sk" onclick={() => { tick(); palette = true; }} aria-label="Todos los atajos"><span>Más</span></button>
        <!-- Sin la fila del trackpad abajo (en horizontal, o con el trackpad expandido), sus botones vienen aquí. -->
        {#if padBeside || padBig}
          <button class="sk icon" class:new={clipNew} onclick={openClip} aria-label="Portapapeles"><Icon name="paste" size={15} /></button>
          <button class="sk icon" onclick={pickFiles} aria-label="Subir archivos al {kind}"><Icon name="upload" size={15} /></button>
          <button class="sk icon gear" onclick={() => { tick(); sheet = !sheet; }} aria-label="Ajustes"><Icon name="gear" size={15} /></button>
        {/if}
        {#if macDisplays.length > 1}
          <button class="sk icon" onclick={openPicker} aria-label="Cambiar de pantalla"><Icon name="monitor" size={15} /></button>
        {/if}
        <!-- Alterna entre los dos modos; el ícono es el del modo actual. -->
        <button class="sk icon" class:on={screenInput !== "touch"} onclick={nextInput}
          aria-label="Mouse: {input.name}. Tocar para cambiar"><Icon name={input.icon} size={16} /></button>
        <!-- Pantalla completa arriba, lejos de donde se sostiene el teléfono (abajo se tocaba sin querer). -->
        <button class="sk icon" onclick={() => { tick(); setDeck("full"); }} aria-label="Pantalla completa"><Icon name="expand" size={15} /></button>
      </div>
      {#if padBig}
        <div class="padbox" style:flex={padBigH != null ? `0 0 ${padBigH}px` : null}>{@render padArea()}</div>
      {:else}
        <div class="kbwrap" class:fill={!landscape} bind:this={kbwrapEl}><MacKeyboard {kb} version={kbVersion} keyH={kbH} fill={!landscape} vibrate={keyHaptic} /></div>
      {/if}
      {#if !padBeside && !padBig}
        <div class="padrow">
          <div class="side">
            <button class="round" onclick={pickFiles} aria-label="Subir archivos al {kind}"><Icon name="upload" size={20} /></button>
            <span class="cap">Subir</span>
          </div>
          <div class="padbox">{@render padArea()}</div>
          <div class="side">
            <button class="round" class:new={clipNew} onclick={openClip} aria-label="Portapapeles"><Icon name="paste" size={20} /></button>
            <span class="cap">Copiar</span>
            <button class="round gear" onclick={() => { tick(); sheet = true; }} aria-label="Ajustes"><Icon name="gear" size={20} /></button>
            <span class="cap">Ajustes</span>
          </div>
        </div>
      {/if}
    </div>
  {:else if connected}
    <button class="kb-fab" onclick={() => { tick(); setDeck("kbpad"); }} aria-label="Mostrar teclado y trackpad"><Icon name="kbpad" size={22} /></button>
  {/if}
  {#if passOpen}
    <form class="clip" aria-label="Contraseña del {kind}" onsubmit={submitPassword}>
      <div class="clip-h">Contraseña del {kind} <button type="button" class="x" onclick={() => { passOpen = false; passText = ""; }} aria-label="Cerrar"><Icon name="close" size={16} /></button></div>
      <input class="pass" type="password" autocomplete="off" bind:value={passText} placeholder="Escríbela o pégala" aria-label="Contraseña" use:focusNow />
      <button class="wide" disabled={!passText}>Desbloquear</button>
      {#if passMsg}<div class="clip-l">{passMsg}</div>{/if}
    </form>
  {/if}
  {#if offer}
    <div class="clip" role="dialog" aria-label="Guardar la contraseña">
      <div class="clip-h">¿Guardar la contraseña de este {kind}?</div>
      <div class="clip-l">La próxima vez que entres con tu huella o Face ID, se desbloqueará solo. Queda cifrada en este teléfono.</div>
      <div class="clip-b">
        <button class="wide" onclick={saveOffer}>Sí, guardar</button>
        <button class="wide alt" onclick={() => (offer = null)}>Ahora no</button>
      </div>
      <button class="link" onclick={neverOffer}>No volver a preguntar</button>
    </div>
  {/if}
  {#if clipOpen}
    <div class="clip" role="dialog" aria-label="Portapapeles">
      <div class="clip-h">Portapapeles <button class="x" onclick={() => (clipOpen = false)} aria-label="Cerrar"><Icon name="close" size={16} /></button></div>
      <div class="clip-l">Copiado en el {kind}</div>
      <div class="clip-t selectable" class:empty={!macClip}>{macClip || `Nada todavía: copia algo en el ${kind}.`}</div>
      <button class="wide" disabled={!macClip} onclick={copyToPhone}>Copiar al iPhone</button>
      <div class="clip-l">Desde el iPhone</div>
      <div class="clip-b">
        <button class="wide" onclick={() => pasteToMac(true)}>Pegar en el {kind}</button>
        <button class="wide alt" onclick={() => pasteToMac(false)}>Solo copiar</button>
      </div>
      {#if clipMsg}<div class="clip-m">{clipMsg}</div>{/if}
    </div>
  {/if}
  {#if lat}
    <div class="clip" role="dialog" aria-label="Latencia">
      <div class="clip-h">Latencia de punta a punta
        {#if lat.result || lat.error}<button class="x" onclick={() => (lat = null)} aria-label="Cerrar"><Icon name="close" size={16} /></button>{/if}</div>
      {#if lat.error}
        <div class="clip-m">{lat.error}</div>
      {:else if lat.result}
        {@const r = lat.result}
        {#if r.n}
          <div class="lat-big">{Math.round(r.totalP50)} ms <span>mediana · peor {Math.round(r.totalP90)} ms (p90)</span></div>
          <div class="clip-l">Red (ida y vuelta): {Math.round(r.netP50)} ms · {kind} + video + teléfono: {Math.round(r.totalP50 - r.netP50)} ms</div>
          <div class="clip-l">{r.n} pruebas{r.lost ? `, ${r.lost} sin ver el cambio` : ""}. Quedó también en el log del {kind}.</div>
        {:else}
          <div class="clip-m">No se vio ningún cambio en {r.lost} pruebas.</div>
        {/if}
      {:else}
        <div class="clip-l">Midiendo… {lat.done}/{lat.total}. Verás un cuadro parpadear arriba a la izquierda del {kind}.</div>
      {/if}
    </div>
  {/if}
  {#if screenPicker}
    <div class="clip picker" role="dialog" aria-label="Pantalla del {kind}">
      <div class="clip-h">Pantalla del {kind} <button class="x" onclick={() => (screenPicker = false)} aria-label="Cerrar"><Icon name="close" size={16} /></button></div>
      <!-- Tarjetas en el orden del escritorio, de izquierda a derecha. La imagen es fija: lo que mostraba
           cada monitor al abrir el selector. -->
      <div class="cards">
        {#each orderedDisplays as d (d.id)}
          {@const on = d.id === activeMonitor}
          <button class="card" class:on onclick={() => chooseMonitor(d.id)} aria-pressed={on}
            use:scrollIntoViewIf={on}>
            <div class="thumb" style:aspect-ratio={`${d.frame?.w ?? d.pt.w} / ${d.frame?.h ?? d.pt.h}`}>
              {#if thumbs[d.id]}<img src={thumbs[d.id]} alt="" />{:else}<span class="thumb-wait"><Icon name="monitor" size={22} /></span>{/if}
              {#if on}<span class="badge">En el teléfono</span>{/if}
            </div>
            <span class="card-name">{d.name}</span>
            <span class="card-where">{whereIs(d)}</span>
          </button>
        {/each}
      </div>
      {#if !isWin}
        <div class="seg">{@render displayOptions()}</div>
        <div class="clip-l">{displayPref === "virtual"
          ? "A la medida: el teléfono reemplaza ese monitor con su forma; los demás siguen igual."
          : "Tal cual: se ve el monitor completo, con bordes si no tiene la forma del teléfono."}</div>
      {/if}
    </div>
  {/if}
  <input type="file" multiple hidden bind:this={fileInput} onchange={(e) => sendFiles((e.currentTarget as HTMLInputElement).files)} />
  {#if inputMsg}<div class="input-msg" role="status">{inputMsg}</div>{/if}
  {#if upload && !topbar}
    <div class="upload" class:error={upload.error} role="status">
      <span>{upload.text}</span>
      {#if upload.pct != null}<div class="bar"><div style:width="{upload.pct}%"></div></div>{/if}
    </div>
  {/if}
  {#if palette}
    <Palette {commands} onRun={(c) => kb.shortcut(c.keys)} onClose={() => (palette = false)} />
  {/if}

  {#if topbar}
    <!-- Estado en la franja de la barra de estado de iOS. Solo información: iOS se queda con los toques en esa
         zona, así que ahí no va ningún botón (los hubo y no respondían). Los controles van en la fila de atajos. -->
    <div class="topbar">
      <div class="tb-status" class:ok={connected}>
        <span class="dot {connected ? quality : ''}"></span><span class="tb-name">{connected ? displayName(pairing) : "Sin conexión"}</span>
        {#if connected && stats.rttMs != null}<span class="tb-rtt">{Math.round(stats.rttMs)} ms</span>{/if}
      </div>
      {#if upload}
        <!-- Subidas en la propia barra, no en un aviso encima del video. -->
        <div class="tb-upload" class:error={upload.error} role="status">
          <span>{upload.text}</span>
          {#if upload.pct != null}<div class="bar"><div style:width="{upload.pct}%"></div></div>{/if}
        </div>
      {/if}
    </div>
  {:else if !padBeside}
    <!-- Con el trackpad al costado la pastilla quedaba encima de él (robaba toques): ahí Ajustes va en la fila de atajos. -->
    <button class="pill" class:ok={connected} onclick={() => (sheet = !sheet)} aria-label="Ajustes y estado">
      <span class="dot"></span>{connected ? displayName(pairing) : "Sin conexión"}
    </button>
  {/if}

  {#if sheet}
    <div class="sheet" class:under={topbar} role="dialog">
      <h2>{displayName(pairing)}</h2>

      <div class="seg-label">Al tocar la pantalla</div>
      <div class="seg">
        {#each INPUTS as i (i.id)}<button class:on={screenInput === i.id} onclick={() => setScreenInput(i.id)}>{i.short}</button>{/each}
      </div>
      {#if isWin}
        <div class="seg-label">Teclado</div>
        <div class="seg">
          <button class:on={kbPref === "windows"} disabled={!rawOk} onclick={() => setKeyboard("windows")}>Windows</button>
          <button class:on={kbPref === "mac"} disabled={!rawOk} onclick={() => setKeyboard("mac")}>Mac (⌘ es Ctrl)</button>
        </div>
      {:else}
        <!-- El host de Windows todavía no manda sonido. -->
        <div class="seg-label">Sonido del Mac en el teléfono</div>
        <div class="seg">
          <button class:on={macSound} onclick={() => setMacSound(true)}>Sí</button>
          <button class:on={!macSound} onclick={() => setMacSound(false)}>No</button>
        </div>
      {/if}
      <div class="seg-label">Sonido al tocar una tecla o hacer clic</div>
      <div class="seg">
        <button class:on={keySound} onclick={() => { keySound = true; setSound(true); tick(); }}>Sí</button>
        <button class:on={!keySound} onclick={() => { keySound = false; setSound(false); }}>No</button>
      </div>
      <div class="seg-label">Vibración al tocar una tecla</div>
      <div class="seg">
        <button class:on={keyHaptic} onclick={() => { keyHaptic = true; setHaptic(true); haptic(); }}>Sí</button>
        <button class:on={!keyHaptic} onclick={() => { keyHaptic = false; setHaptic(false); }}>No</button>
      </div>
      {#if !isWin}
        <div class="seg-label">Pantalla del Mac</div>
        <div class="seg">
          {@render displayOptions()}
        </div>
      {/if}
      {#if macDisplays.length > 1}
        <div class="seg sheet-mon">
          <button onclick={() => { sheet = false; openPicker(); }}>
            En el teléfono: {macDisplays.find((d) => d.id === activeMonitor)?.name ?? "—"} · Cambiar…</button>
        </div>
      {/if}
      {#if displayMode === "virtual"}
        <div class="seg-label">Tamaño de la interfaz del Mac</div>
        <div class="seg">
          {#each [[0.65, "Más espacio"], [0.8, "Normal"], [0.9, "Grande"], [1, "Muy grande"]] as [v, name] (v)}
            <button class:on={uiScale === v} onclick={() => (uiScale = v as number)}>{name}</button>
          {/each}
        </div>
      {/if}
      {#if mode === "compacto"}
        <div class="seg-label">Cerrado, en vertical</div>
        <div class="seg">
          <button class:on={rotPref === 90} onclick={() => (rotPref = 90)}>Girar ↺</button>
          <button class:on={rotPref === -90} onclick={() => (rotPref = -90)}>Girar ↻</button>
          <button class:on={rotPref === 0} onclick={() => (rotPref = 0)}>No girar</button>
        </div>
      {/if}

      {#if hasPass}
        <div class="seg-label">Al entrar, el {kind} se desbloquea solo</div>
        <div class="seg"><button onclick={forgetPass}>Olvidar la contraseña guardada</button></div>
      {:else if pairing.noPass}
        <div class="seg-label">Desbloquear solo al entrar</div>
        <div class="seg"><button onclick={(e) => { pairing.noPass = false; savePairing(pairing).catch(() => {}); (e.currentTarget as HTMLButtonElement).textContent = "Listo: te preguntaré al desbloquearlo"; }}>Volver a preguntar si guardar la contraseña</button></div>
      {/if}

      <details class="diag">
      <summary>Detalles de conexión</summary>
      <dl>
        <dt>Estado</dt><dd>{connected ? "Conectado" : message}</dd>
        {#if connected && hostKnown}
          <dt>App del {kind}</dt>
          <dd>
            {hostInfo ? `Tinybook ${hostInfo.version} · protocolo rev ${hostInfo.rev}` : "versión anterior a la 0.2.0"}
            {#if hostUpd?.state === "available"}
              · <button class="link" onclick={() => hostUpdateEl?.install()}>Actualizar a {hostUpd.version}</button>
            {:else if hostUpd?.state === "current"}
              · al día
            {:else if hostUpd?.state === "checking"}
              · buscando…
            {:else if hostUpd?.state === "failed" || hostUpd?.state === "unsupported"}
              · {hostUpd.message}
            {:else if hostInfo?.canUpdate}
              · <button class="link" onclick={() => session.requestHostUpdate("check")}>Buscar actualización</button>
            {/if}
          </dd>
        {/if}
        {#if hasPosture}<dt>Modo</dt><dd>{MODE_NAMES[mode]}</dd>{/if}
        {#if connected}
          <dt>Viewport</dt><dd>{vw}×{vh} · visible {Math.round(vvH)} · lvh {lvhH} · pliegue {foldAt != null ? Math.round(foldAt) : "—"}</dd>
          <dt>Pantalla</dt><dd>{displayState ? `${displayState.mode === "virtual" ? "A la medida" : "Tal cual"} · ${macDisplays.find((d) => d.id === activeMonitor)?.name ?? "—"} · ${Math.round(displayState.w)}×${Math.round(displayState.h)} pt` : "—"}</dd>
          <dt>Ruta</dt><dd>{stats.route ?? "—"}</dd>
          <dt>Relevo</dt><dd>{stats.relay ?? "—"}</dd>
          <dt>Ida y vuelta de red</dt><dd>{stats.rttMs != null ? `${Math.round(stats.rttMs)} ms` : "—"}</dd>
          <dt>Video</dt><dd>{stats.width ? `${stats.width}×${stats.height} · ${Math.round(stats.fps ?? 0)} fps` : "—"}</dd>
          <dt>Bitrate</dt><dd>{stats.kbps != null ? `${(stats.kbps / 1000).toFixed(1)} Mbps` : "—"}</dd>
          <dt>Recepción</dt><dd>{stats.jitterMs != null ? `buffer ${Math.round(stats.jitterMs)} ms · decode ${(stats.decodeMs ?? 0).toFixed(1)} ms · ${stats.dropped ?? 0} descartados` : "—"}</dd>
          <dt>Envío ({kind})</dt><dd>{stats.tx?.fps != null ? `${Math.round(stats.tx.fps)} fps · encode ${(stats.tx.encodeMs ?? 0).toFixed(1)} ms · ${stats.tx.limitedBy ?? "?"}` : "—"}</dd>
        {/if}
      </dl>
      <!-- Avanzado: casi nunca se toca, por eso va aquí y no con los ajustes. -->
      {#if directVideoSupported()}
        <div class="seg-label">Transporte de video</div>
        <div class="seg">
          <button class:on={!directOn} onclick={() => setDirect(false)}>WebRTC</button>
          <button class:on={directOn} onclick={() => setDirect(true)}>Directo</button>
        </div>
      {/if}
      <button class="wide" onclick={runLatency} disabled={!connected || !!(lat && !lat.result && !lat.error)}>Medir latencia</button>
      </details>
      <div class="actions">
        <!-- Olvidar el computador está en la lista (menú ⋯, con confirmación): aquí se tocaba queriendo solo salir. -->
        {#if !connected}<button onclick={retry}>Reconectar</button>{/if}
        <button onclick={disconnect}>Desconectar</button>
        <button onclick={() => (sheet = false)}>Cerrar</button>
      </div>
    </div>
  {/if}
  {#if morphing}
    <div class="pad ghost" bind:this={ghostEl} aria-hidden="true"><span class="pad-size"><Icon name={padBig ? "shrink" : "grow"} size={15} /></span></div>
  {/if}
  <HostUpdate bind:this={hostUpdateEl} host={hostInfo} known={hostKnown} update={hostUpd} {connected}
    request={(a) => session.requestHostUpdate(a)} {onBack} />
</div>

<style>
  .stage {
    position: fixed; left: 0; right: 0; top: 0; background: #000; overflow: hidden; display: flex; flex-direction: column;
    /* Abajo no se reserva la zona segura completa: el teclado y el trackpad pueden llegar casi al borde. */
    padding: env(safe-area-inset-top) env(safe-area-inset-right) 0 env(safe-area-inset-left);
  }
  /* Mide 100lvh. Solo se usa sin giro, cuando el escenario no tiene transform y "fixed" es relativo al viewport. */
  .lvh-probe { position: fixed; top: 0; left: 0; width: 0; height: 100lvh; visibility: hidden; pointer-events: none; }
  /* Escenario girado (coords.ts): el relleno de cada lado toma la zona segura del borde físico que le toca. */
  .stage.rot-cw, .stage.rot-ccw { transform-origin: 0 0; }
  .stage.rot-cw { padding: env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left) env(safe-area-inset-top); }
  .stage.rot-ccw { padding: env(safe-area-inset-left) env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom); }
  /* La columna de la pantalla (con el trackpad debajo en horizontal); su base la fija screenBasis. */
  .main { position: relative; flex: 0 0 100%; min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  /* Con el trackpad debajo, la pantalla toma la proporción del Mac (sin bordes) y el trackpad el resto. */
  /* Horizontal con teclado Mac: el teclado (y su barra) a su alto; la pantalla, lo que sobra. */
  .kb-land .main { flex-grow: 1; }
  .kb-land .deck { flex: 0 0 auto; padding-top: 6px; }
  /* Trackpad al lado de la pantalla: el video con su proporción a todo el alto y el trackpad en el resto. */
  .main.beside { flex-direction: row; }
  .screen.fit { flex: 0 1 auto; height: 100%; }
  .pad-beside { flex: 1 1 0; min-width: 120px; min-height: 0; margin: 8px 8px 4px 10px; }
  .screen {
    position: relative; flex: 1 1 0; min-width: 0; min-height: 0; overflow: hidden;
    touch-action: none; -webkit-user-select: none; user-select: none; -webkit-touch-callout: none;
  }
  .surface { position: absolute; transform-origin: 0 0; will-change: transform; pointer-events: none; }
  /* Hasta medir el video (primer cuadro) la superficie no tiene tamaño: el video ocupa la pantalla. */
  .surface[style*="width: 0px"] { inset: 0; width: 100% !important; height: 100% !important; }
  video { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; opacity: 0; transition: opacity .25s; pointer-events: none; }
  .zoom-badge {
    position: absolute; left: 50%; bottom: 10px; transform: translateX(-50%); z-index: 4; padding: 6px 12px; font-size: 13px;
    background: rgba(30, 30, 32, .78); backdrop-filter: blur(20px); -webkit-backdrop-filter: blur(20px); border-radius: 999px;
  }
  video.visible { opacity: 1; }
  canvas.direct { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; opacity: 0; pointer-events: none; }
  canvas.direct.visible { opacity: 1; }

  .deck { flex: 1; min-width: 0; min-height: 0; display: flex; padding: 10px; background: #0b0b0c; border-top: 1px solid #1f1f22; }
  .deck { flex-direction: column; gap: 6px; padding-bottom: calc(env(safe-area-inset-bottom) * .45 + 4px); }
  /* Con el teclado de iOS abierto o un teclado acoplado, la pantalla toma el espacio que quede. */
  /* Con el teclado de iOS arriba, el trackpad (si está activo) queda como una franja: sirve para el hover. */
  /* Con el teclado de iOS arriba, la zona segura inferior la ocupa el teclado: sin relleno extra. */
  /* Fila de atajos: teclas del mismo estilo que el teclado, con ícono y nombre corto. */
  .kbar { display: flex; gap: 4px; padding: 0 4px; }
  .kbar .sk {
    flex: 1 1 0; min-width: 0; height: 32px; padding: 0 4px; display: flex; align-items: center; justify-content: center; gap: 4px;
    border-radius: 8px; color: #aeaeb2; font-size: 11.5px; font-weight: 500; white-space: nowrap; overflow: hidden;
    /* Mismo material que los modificadores del teclado (MacKeyboard). */
    background-color: #28282b; background-image: linear-gradient(rgba(255, 255, 255, .045), rgba(255, 255, 255, 0) 55%, rgba(0, 0, 0, .05));
    box-shadow: inset 0 .5px 0 rgba(255, 255, 255, .13), inset 0 -1px 0 rgba(0, 0, 0, .22), 0 1px 0 rgba(0, 0, 0, .85), 0 2px 4px rgba(0, 0, 0, .28);
    transition: background-color .18s ease-out;
  }
  .kbar .sk span { overflow: hidden; text-overflow: ellipsis; }
  .kbar .sk.esc { flex: .7 1 0; font-size: 13px; }
  /* Ancho fijo: el botón de modo no se corre bajo el dedo al dar la vuelta (la fila cambia de botones). */
  .kbar .sk.icon { flex: 0 0 36px; }
  /* Con más botones en la fila no caben los nombres: quedan los íconos. */
  .kbar.tight .sk :global(svg + span) { display: none; }
  .kbar .sk.on { color: var(--accent); }
  .kbar .sk:active { background-color: #636368; color: #fff; transition: none; }
  /* Trackpad con columnas de botones a los lados (subir, pantalla completa, ajustes). */
  .padrow { flex: 1; min-height: 112px; display: flex; gap: 10px; align-items: stretch; }
  .padbox { position: relative; flex: 1 1 0; min-width: 0; min-height: 0; display: flex; }
  .padbox .pad { min-height: 0; }
  /* Arriba a la izquierda: lejos de los pulgares, que descansan abajo. El área que se toca es mayor que lo que se ve. */
  .pad-size {
    position: absolute; top: 0; left: 0; width: 44px; height: 44px; padding: 0; display: grid; place-items: center;
    background: none; color: #8e8e93; border-radius: 16px 0 12px 0;
  }
  /* Durante la animación se ve la lámina; el trackpad real sigue recibiendo toques. */
  .pad.hidden, .pad-size.hidden { opacity: 0; }
  .pad-size:active { color: #fff; background: rgba(255, 255, 255, .08); }
  .side { flex: 0 0 48px; display: flex; flex-direction: column; justify-content: center; align-items: center; gap: 14px; }
  .round {
    width: 46px; height: 46px; padding: 0; border-radius: 50%; display: grid; place-items: center; color: #aeaeb2;
    background-color: #28282b; background-image: linear-gradient(rgba(255, 255, 255, .045), rgba(255, 255, 255, 0) 55%, rgba(0, 0, 0, .05));
    box-shadow: inset 0 .5px 0 rgba(255, 255, 255, .13), inset 0 -1px 0 rgba(0, 0, 0, .22), 0 1px 0 rgba(0, 0, 0, .85), 0 2px 4px rgba(0, 0, 0, .28);
    transition: background-color .18s ease-out;
  }
  .round:active { background-color: #636368; color: #fff; transition: none; }
  /* Dos botones con su nombre deben caber en el alto mínimo del trackpad (~110 px): botones de 40 px. */
  .side { gap: 2px; justify-content: space-evenly; min-height: 0; overflow: hidden; }
  .side .round { width: 40px; height: 40px; flex: 0 0 auto; }
  .round.new, .sk.new { position: relative; }
  .round.new::after, .sk.new::after {
    content: ""; position: absolute; top: 2px; right: 2px; width: 8px; height: 8px; border-radius: 50%; background: #0a84ff;
  }
  .clip {
    position: absolute; left: 50%; bottom: calc(env(safe-area-inset-bottom) + 16px); transform: translateX(-50%); z-index: 25;
    width: min(92%, 420px); padding: 14px; border-radius: 18px; display: flex; flex-direction: column; gap: 8px;
    background: rgba(30, 30, 32, .94); backdrop-filter: blur(30px); -webkit-backdrop-filter: blur(30px); box-shadow: 0 10px 40px rgba(0, 0, 0, .6);
  }
  .clip-h { display: flex; justify-content: space-between; align-items: center; font-size: 16px; font-weight: 600; }
  /* Selector de pantallas: tarjetas que se desplazan de lado y se detienen en cada una. */
  .picker { width: min(94%, 560px); }
  .cards {
    display: flex; gap: 12px; overflow-x: auto; scroll-snap-type: x mandatory; padding: 4px 2px 6px;
    -webkit-overflow-scrolling: touch; scrollbar-width: none;
  }
  .cards::-webkit-scrollbar { display: none; }
  .card {
    flex: 0 0 auto; scroll-snap-align: center; display: flex; flex-direction: column; align-items: center; gap: 3px;
    padding: 0; background: none; color: var(--text-1);
  }
  .thumb {
    position: relative; height: 112px; max-width: 220px; border-radius: 10px; overflow: hidden; background: #1c1c1e;
    outline: 2px solid transparent; outline-offset: 2px; transition: outline-color .15s;
  }
  .card.on .thumb { outline-color: #0a84ff; }
  .card:active .thumb { opacity: .75; }
  .thumb img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .thumb-wait { position: absolute; inset: 0; display: grid; place-items: center; color: var(--text-3); }
  .badge {
    position: absolute; left: 6px; bottom: 6px; padding: 2px 7px; border-radius: 6px; font-size: 11px; font-weight: 600;
    background: #0a84ff; color: #fff;
  }
  .card-name { font-size: 13px; font-weight: 600; margin-top: 4px; }
  .card-where { font-size: 11px; color: var(--text-3); min-height: 13px; }
  .sheet-mon { margin-top: 6px; }
  .sheet-mon button { white-space: normal; text-align: left; }
  .clip-h .x { padding: 4px; background: none; color: var(--text-2); }
  .clip-l { font-size: 12px; color: var(--text-3); margin-top: 4px; }
  .clip-t {
    max-height: 96px; overflow: auto; padding: 8px 10px; border-radius: 10px; background: var(--bg-3); font-size: 14px;
    white-space: pre-wrap; word-break: break-word; -webkit-user-select: text; user-select: text;
  }
  .clip-t.empty { color: var(--text-3); }
  .clip-b { display: flex; gap: 8px; }
  .clip .wide { width: 100%; padding: 10px; font-size: 15px; border-radius: 10px; background: #0a84ff; color: #fff; }
  .clip .wide:disabled { opacity: .4; }
  .clip .wide.alt { background: #3a3a3c; }
  .clip .link { background: none; padding: 6px; font-size: 13.5px; color: var(--text-3); }
  .clip-m { font-size: 13px; color: var(--text-2); text-align: center; }
  .cap { font-size: 10px; line-height: 12px; color: var(--text-3); }
  .side .cap + .round { margin-top: 4px; }
  .kbwrap { flex: 0 0 auto; }
  /* Trackpad expandido: no llega al fondo, donde iOS tiene el gesto de cerrar la app. */
  .deck.big { padding-bottom: calc(env(safe-area-inset-bottom) + 14px); }
  .input-msg {
    position: absolute; left: 50%; top: 40%; transform: translate(-50%, -50%); z-index: 24; padding: 10px 16px; border-radius: 12px;
    background: rgba(30, 30, 32, .92); color: var(--text-1); font-size: 15px; font-weight: 600; pointer-events: none;
  }
  /* En vertical el teclado se lleva ~72 % del alto de los controles y el trackpad el resto (mín. 96 px). */
  .kbwrap.fill { flex: 2.6 1 0; min-height: 0; }
  .deck { background: #0a0a0b; }
  .upload {
    position: absolute; left: 50%; top: calc(env(safe-area-inset-top) + 10px); transform: translateX(-50%); z-index: 30;
    width: min(92%, 420px); padding: 10px 14px; border-radius: 12px; font-size: 14px; color: var(--text-1);
    background: rgba(30, 30, 32, .92); backdrop-filter: blur(20px); -webkit-backdrop-filter: blur(20px);
    box-shadow: 0 6px 24px rgba(0, 0, 0, .5); pointer-events: none;
  }
  .upload span { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .upload.error { color: #ff9f0a; }
  .upload .bar { margin-top: 8px; height: 4px; border-radius: 2px; background: #3a3a3c; overflow: hidden; }
  .upload .bar div { height: 100%; background: #0a84ff; transition: width .2s; }
  .unlock {
    position: absolute; left: 50%; bottom: 14px; transform: translateX(-50%); z-index: 5; display: flex; align-items: center; gap: 8px;
    padding: 11px 18px; border-radius: 999px; font-size: 15px; font-weight: 600; color: var(--text-1);
    background: rgba(30, 30, 32, .85); backdrop-filter: blur(20px); -webkit-backdrop-filter: blur(20px);
  }
  .pass { width: 100%; box-sizing: border-box; padding: 11px 12px; border: 0; border-radius: 10px; font-size: 16px; color: var(--text-1); background: rgba(255, 255, 255, .1); }
  .kb-fab {
    position: absolute; right: calc(env(safe-area-inset-right) + 12px); bottom: calc(env(safe-area-inset-bottom) + 12px); z-index: 5;
    display: grid; place-items: center; width: 50px; height: 50px; padding: 0; border-radius: 50%; color: var(--text-1); opacity: .85;
    background: rgba(30, 30, 32, .78); backdrop-filter: blur(20px); -webkit-backdrop-filter: blur(20px);
  }
  /* Superficie de vidrio oscuro, como un Magic Trackpad negro: un brillo muy leve de arriba hacia abajo, un
     reflejo diagonal apenas visible, borde fino de luz y asentada en el chasis (sombra hacia adentro arriba).
     Sin el rótulo "Trackpad": la forma ya lo dice. */
  .pad {
    flex: 1; min-height: 96px; border-radius: 16px; position: relative; overflow: hidden;
    background-color: #1c1c1f;
    background-image:
      linear-gradient(155deg, rgba(255, 255, 255, .035) 0%, rgba(255, 255, 255, 0) 38%),
      linear-gradient(rgba(255, 255, 255, .025), rgba(0, 0, 0, .06));
    box-shadow: inset 0 0 0 .5px rgba(255, 255, 255, .14), inset 0 1px 0 rgba(255, 255, 255, .06),
      inset 0 2px 6px rgba(0, 0, 0, .35), 0 1px 0 rgba(255, 255, 255, .04);
    touch-action: none; -webkit-user-select: none; user-select: none; -webkit-touch-callout: none;
  }
  .pad.ghost { position: absolute; z-index: 3; min-height: 0; pointer-events: none; will-change: left, top, width, height; }
  /* Brillo bajo el dedo: aparece al tocar, sigue al dedo y se apaga al soltar. */
  .glow {
    position: absolute; width: 96px; height: 96px; margin: -48px 0 0 -48px; border-radius: 50%; pointer-events: none;
    background: radial-gradient(circle, rgba(255, 255, 255, .10) 0%, rgba(255, 255, 255, .04) 35%, rgba(255, 255, 255, 0) 70%);
    opacity: 0; transition: opacity .25s ease-out;
  }
  .glow.on { opacity: 1; transition: opacity .08s; }

  .ring {
    position: absolute; width: 34px; height: 34px; margin: -17px 0 0 -17px; border-radius: 50%; pointer-events: none;
    border: 2px solid rgba(10, 132, 255, .9); animation: ring .45s ease-out forwards;
  }
  @keyframes ring { from { transform: scale(.4); opacity: 1; } to { transform: scale(1.2); opacity: 0; } }

  .loupe {
    position: absolute; width: 132px; height: 132px; border-radius: 50%; pointer-events: none; display: none;
    box-shadow: 0 0 0 2px rgba(255, 255, 255, .85), 0 8px 30px rgba(0, 0, 0, .6); background: #000;
  }
  .loupe.on { display: block; }

  .status {
    position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: 6px; padding: 24px; text-align: center;
  }
  .status p { margin: 0; color: var(--text-2); max-width: 420px; line-height: 1.4; }
  .status.problem { background: rgba(0, 0, 0, .88); z-index: 4; overflow-y: auto; justify-content: safe center; padding: 12px 16px; font-size: 14px; }
  .status.problem .acts { display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; margin-top: 8px; }
  .status.problem .acts button { padding: 9px 14px; font-size: 14px; }
  .status.problem strong { color: var(--text-1); }
  .status.problem code { max-width: 420px; padding: 8px 10px; border-radius: 8px; background: rgba(255, 255, 255, .1); font-size: 12px; overflow-wrap: anywhere; user-select: text; -webkit-user-select: text; }
  .status .host { color: var(--text-3); font-size: 13px; margin-bottom: 10px; }
  .spinner {
    width: 26px; height: 26px; border-radius: 50%; margin-bottom: 10px;
    border: 3px solid rgba(255, 255, 255, .15); border-top-color: #fff; animation: spin .8s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }

  .pill {
    position: absolute; top: calc(env(safe-area-inset-top) + 8px); right: calc(env(safe-area-inset-right) + 10px);
    display: flex; align-items: center; gap: 7px; padding: 6px 12px; font-size: 13px; font-weight: 600;
    background: rgba(30, 30, 32, .72); backdrop-filter: blur(20px) saturate(1.6); -webkit-backdrop-filter: blur(20px) saturate(1.6);
    border-radius: 999px; color: var(--text-1); opacity: .9; z-index: 5;
  }
  .pill.ok { opacity: .55; }
  .safe-probe { position: fixed; top: 0; left: 0; width: 0; height: env(safe-area-inset-top); visibility: hidden; pointer-events: none; }
  /* Ocupa solo la mitad izquierda de la franja: a la derecha están la hora, el wifi y la batería de iOS. */
  .topbar {
    position: absolute; top: 0; left: calc(env(safe-area-inset-left) + 10px); right: 42%; height: env(safe-area-inset-top);
    display: flex; align-items: flex-end; gap: 6px; padding-bottom: 6px; z-index: 5; pointer-events: none;
  }
  .tb-status {
    min-width: 0; flex: 0 1 auto; height: 28px; display: flex; align-items: center; gap: 6px; padding: 0 6px 0 2px;
    background: none; color: var(--text-1); font-size: 13px; font-weight: 600; white-space: nowrap; border-radius: 8px;
  }
  .tb-name { overflow: hidden; text-overflow: ellipsis; }
  .tb-rtt { color: var(--text-3); font-weight: 500; font-size: 12px; font-variant-numeric: tabular-nums; }
  .tb-status .dot { flex: 0 0 auto; }
  .tb-status.ok .dot.good { background: var(--green); }
  .tb-status.ok .dot.fair { background: var(--yellow); }
  .tb-status.ok .dot.poor { background: #ff9f0a; }
  .tb-upload { flex: 1 1 0; min-width: 0; height: 28px; display: flex; flex-direction: column; justify-content: center; gap: 4px; font-size: 12px; color: var(--text-2); }
  .tb-upload span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tb-upload.error { color: #ff9f0a; }
  .tb-upload .bar { height: 3px; border-radius: 2px; background: #3a3a3c; overflow: hidden; }
  .tb-upload .bar div { height: 100%; background: #0a84ff; transition: width .2s; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--yellow); }
  .pill.ok .dot { background: var(--green); }

  .sheet {
    position: absolute; top: calc(env(safe-area-inset-top) + 48px); right: calc(env(safe-area-inset-right) + 10px); z-index: 6;
    /* Con la barra propia la hoja sale justo debajo de la franja, desde la izquierda (donde está el botón). */
    width: min(340px, calc(100vw - 20px)); max-height: calc(100vh - 70px); overflow: auto; padding: 16px; border-radius: 18px;
    background: rgba(30, 30, 32, .9); backdrop-filter: blur(30px) saturate(1.8); -webkit-backdrop-filter: blur(30px) saturate(1.8);
    box-shadow: 0 10px 40px rgba(0, 0, 0, .5);
  }
  .sheet.under { top: calc(env(safe-area-inset-top) + 6px); left: calc(env(safe-area-inset-left) + 10px); right: auto; max-height: calc(100vh - env(safe-area-inset-top) - 16px); }
  .sheet h2 { font-size: 16px; margin: 0 0 10px; }
  .diag button.link { background: none; border: 0; padding: 0; min-height: 0; color: var(--blue); font: inherit; }
  /* Ajustes en el naranja de la app, con brillo: se encuentra sin leer. */
  .kbar .sk.gear, .round.gear { color: var(--accent); }
  .gear :global(svg) { filter: drop-shadow(0 0 5px var(--accent)); }
  .diag .wide { width: 100%; margin-top: 10px; font-size: 14px; }
  .lat-big { font-size: 28px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .lat-big span { font-size: 13px; font-weight: 400; color: var(--text-2); }
  .seg-label { font-size: 12px; color: var(--text-3); margin: 10px 0 6px; }
  .seg { display: flex; background: var(--bg-3); border-radius: 10px; padding: 2px; }
  .seg { flex-wrap: wrap; } /* con varios monitores las opciones pasan a otra línea */
  .seg button { flex: 1; padding: 7px 8px; font-size: 14px; border-radius: 8px; background: transparent; color: var(--text-2); white-space: nowrap; }
  .seg button.on { background: #636366; color: var(--text-1); }
  dl { display: grid; grid-template-columns: auto 1fr; gap: 6px 12px; margin: 14px 0; font-size: 13.5px; }
  dt { color: var(--text-3); }
  dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .actions { display: flex; flex-direction: column; gap: 8px; }
  .diag { margin: 14px 0 12px; }
  .diag summary { font-size: 13.5px; color: var(--text-3); cursor: pointer; }
  .diag dl { margin-top: 10px; }
  .danger { color: var(--red); }
</style>
