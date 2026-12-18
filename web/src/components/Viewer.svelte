<script lang="ts">
  import { flushSync, onDestroy, onMount } from "svelte";
  import { Session, type Phase, type Stats } from "../lib/session";
  import type { Pairing } from "../lib/pairing";
  import { Pointer, clamp, type Zoom } from "../lib/pointer";
  import { trackpad } from "../lib/trackpad";
  import { touchscreen } from "../lib/touchscreen";
  import Cursor from "./Cursor.svelte";
  import MacKeyboard from "./MacKeyboard.svelte";
  import MacRow from "./MacRow.svelte";
  import Palette from "./Palette.svelte";
  import { Keyboard } from "../lib/keyboard";
  import { SWIPE3 } from "../lib/keys";

  let { pairing, onForget }: { pairing: Pairing; onForget: () => void } = $props();

  let phase = $state<Phase>({ kind: "idle" });
  let stats = $state<Stats>({});
  let video = $state<HTMLVideoElement>();
  let screenEl = $state<HTMLDivElement>();
  let padEl = $state<HTMLDivElement>();
  let loupeEl = $state<HTMLCanvasElement>();
  let sheet = $state(false);
  let session: Session;
  let pointer: Pointer;
  let kb = $state.raw<Keyboard>(null as unknown as Keyboard);
  let kbVersion = $state(0);

  // ---- layout (la detección automática por postura es E4; aquí, manual y recordada) ----
  type Layout = "split" | "full";
  type PointerMode = "touch" | "trackpad";
  type Posture = { type: string; addEventListener(t: "change", f: () => void): void; removeEventListener(t: "change", f: () => void): void };
  const posture = (navigator as Navigator & { devicePosture?: Posture }).devicePosture;
  /** Doblado = dividida (modo laptop o libro); plano o cerrado = completa. Se puede cambiar a mano. */
  const fromPosture = (): Layout | null => (posture ? (posture.type === "folded" ? "split" : "full") : null);
  let layout = $state<Layout>(fromPosture() ?? (localStorage.getItem("layout") as Layout) ?? "full");
  let fullPointer = $state<PointerMode>((localStorage.getItem("fullPointer") as PointerMode) ?? "touch");
  $effect(() => { localStorage.setItem("layout", layout); localStorage.setItem("fullPointer", fullPointer); });

  // ---- teclado: K2 (Mac) o K1 (iOS + fila Mac), recordado por vista; K3 paleta ----
  type KbKind = "mac" | "ios";
  let kbKind = $state<Record<Layout, KbKind>>({
    split: (localStorage.getItem("kb:split") as KbKind) ?? "mac",
    full: (localStorage.getItem("kb:full") as KbKind) ?? "ios",
  });
  $effect(() => { localStorage.setItem("kb:split", kbKind.split); localStorage.setItem("kb:full", kbKind.full); });
  /** En la vista dividida el teclado Mac está siempre; en la completa se abre con el botón. */
  let kbOpenFull = $state(false);
  let iosOpen = $state(false);
  let palette = $state(false);
  /** Trackpad bajo el teclado Mac en la vista dividida (se puede ocultar para tener teclas más grandes). */
  let showPad = $state(localStorage.getItem("pad") !== "0");
  $effect(() => localStorage.setItem("pad", showPad ? "1" : "0"));
  let macRow = $state<{ open(): void; close(): void; reset(): void }>();
  const kind = $derived(kbKind[layout]);
  const k2Visible = $derived(kind === "mac" && (layout === "split" || kbOpenFull));
  const rowVisible = $derived(kind === "ios" && (layout === "split" || kbOpenFull));

  /** El foco tiene que darse dentro del mismo toque (si no, iOS no abre el teclado): se renderiza ya. */
  function openIos() { iosOpen = true; flushSync(); macRow?.open(); }
  function switchKb() {
    kbKind = { ...kbKind, [layout]: kind === "mac" ? "ios" : "mac" };
    if (kbKind[layout] === "ios") { kbOpenFull = true; openIos(); } else { macRow?.close(); iosOpen = false; }
  }
  /** iOS cerró su teclado (botón ✓ o ⌄ del sistema): se vuelve al botón flotante / al botón "Escribir". */
  function iosClosed() {
    if (!iosOpen) return;
    iosOpen = false;
    if (layout === "full" && kind === "ios") kbOpenFull = false;
  }
  function hideKb() { macRow?.close(); iosOpen = false; if (layout === "full") kbOpenFull = false; }
  function toggleFullKb() {
    if (kbOpenFull) { hideKb(); return; }
    kbOpenFull = true;
    if (kind === "ios") openIos(); // openIos hace flushSync antes de enfocar
  }

  // El teclado de iOS achica la vista visible (visualViewport), no la ventana: la app se ajusta a eso.
  let vvH = $state(visualViewport?.height ?? innerHeight), vvTop = $state(visualViewport?.offsetTop ?? 0);

  let vw = $state(innerWidth), vh = $state(innerHeight);
  const landscape = $derived(vw > vh);
  /** La bisagra del Duo está al centro exacto del viewport (medido en la fase 2: 475.5 de 951). La pantalla
   *  termina ahí, descontando la zona segura de arriba (o de la izquierda en libro). Los segmentos que
   *  informa Safari no sirven para esto: sus medidas se salen del viewport (diseno.md). */
  const screenBasis = $derived(
    layout !== "split" ? (k2Visible || rowVisible ? "0px" : "100%")
    : landscape ? `calc(${vw / 2}px - env(safe-area-inset-left))` : `calc(${vh / 2}px - env(safe-area-inset-top))`,
  );

  // ---- cursor, anillo de toque y lupa ----
  let cursor = $state({ x: 0.5, y: 0.5, shape: "arrow", visible: false });
  let content = $state({ x: 0, y: 0, w: 0, h: 0 }); // rect del video dentro de .screen
  let rings = $state<{ id: number; x: number; y: number }[]>([]);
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
      const r = screenEl.getBoundingClientRect();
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
    if (!screenEl || !video?.videoWidth) return;
    const r = screenEl.getBoundingClientRect();
    const s = Math.min(r.width / video.videoWidth, r.height / video.videoHeight);
    const w = video.videoWidth * s, h = video.videoHeight * s;
    content = { x: (r.width - w) / 2, y: (r.height - h) / 2, w, h };
  }

  const view = {
    map(cx: number, cy: number) {
      if (!screenEl || !content.w) return null;
      const r = screenEl.getBoundingClientRect();
      const x = (cx - r.left - content.x + zoom.px) / (content.w * zoom.z);
      const y = (cy - r.top - content.y + zoom.py) / (content.h * zoom.z);
      return x < 0 || y < 0 || x > 1 || y > 1 ? null : { x, y };
    },
    ptPerPx: () => (content.w ? pointer.pt.w / (content.w * zoom.z) : 1),
    zoom: zoomer,
    loupe(at: { clientX: number; clientY: number } | null) {
      if (!at || !screenEl) { loupeAt = null; return; }
      const r = screenEl.getBoundingClientRect();
      loupeAt = { x: at.clientX - r.left, y: at.clientY - r.top };
    },
    ring(cx: number, cy: number) {
      if (!screenEl) return;
      const r = screenEl.getBoundingClientRect();
      const id = ++ringId;
      rings = [...rings, { id, x: cx - r.left, y: cy - r.top }];
      setTimeout(() => (rings = rings.filter((x) => x.id !== id)), 450);
    },
  };

  // Lupa: dibuja la zona bajo el dedo a 2× mientras está activa.
  const LOUPE = 132, ZOOM = 2;
  const loupeOn = $derived(loupeAt !== null);
  $effect(() => {
    if (!loupeOn || !loupeEl || !video) return;
    const ctx = loupeEl.getContext("2d")!;
    let raf = 0;
    const draw = () => {
      if (loupeAt && video!.videoWidth && content.w) {
        const s = (content.w * zoom.z) / video!.videoWidth;   // px CSS por px de video, con el zoom actual
        const vx = (loupeAt.x - content.x + zoom.px) / s, vy = (loupeAt.y - content.y + zoom.py) / s;
        const src = LOUPE / ZOOM / s;
        ctx.clearRect(0, 0, loupeEl!.width, loupeEl!.height);
        ctx.drawImage(video!, vx - src / 2, vy - src / 2, src, src, 0, 0, loupeEl!.width, loupeEl!.height);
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
    let pending = false;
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
    session.onStats = (s) => (stats = s);
    session.onDisplay = (d) => pointer.display(d);
    session.onCursor = (c) => pointer.remote(c);
    session.onStream = (s) => {
      if (!video) return;
      video.srcObject = s;
      if (s) video.play().catch(() => {});
      if (!s) cursor = { ...cursor, visible: false };
    };
    session.start();

    const onResize = () => { vw = innerWidth; vh = innerHeight; requestAnimationFrame(measure); };
    // Al doblar o desplegar, la vista sigue a la postura (300 ms: Safari informa valores intermedios).
    let pt: ReturnType<typeof setTimeout>;
    const onPosture = () => { clearTimeout(pt); pt = setTimeout(() => { const l = fromPosture(); if (l) layout = l; zoom = { z: 1, px: 0, py: 0 }; }, 300); };
    posture?.addEventListener("change", onPosture);
    const onHide = () => { if (document.visibilityState === "hidden" && phase.kind === "connected") { pointer.releaseAll(); kb.releaseAll(); } };
    // En la PWA, innerHeight puede achicarse mientras el teclado de iOS está abierto y no volver a avisar al
    // cerrarse: se vuelve a leer cada vez que cambia la vista visible y el teclado no está.
    const onVV = () => {
      vvH = visualViewport!.height; vvTop = visualViewport!.offsetTop;
      if (!iosOpen) { vw = innerWidth; vh = innerHeight; }
      requestAnimationFrame(measure);
    };
    visualViewport?.addEventListener("resize", onVV);
    visualViewport?.addEventListener("scroll", onVV);
    addEventListener("resize", onResize);
    document.addEventListener("visibilitychange", onHide);
    return () => { visualViewport?.removeEventListener("resize", onVV); visualViewport?.removeEventListener("scroll", onVV); posture?.removeEventListener("change", onPosture); removeEventListener("resize", onResize); document.removeEventListener("visibilitychange", onHide); };
  });
  onDestroy(() => session?.stop());

  // Medir el video cuando cambia el layout o llega el primer cuadro.
  $effect(() => {
    void layout; void screenBasis; void landscape; void vvH;
    if (!screenEl) return;
    const ro = new ResizeObserver(measure);
    ro.observe(screenEl);
    return () => ro.disconnect();
  });

  // Gestos: la pantalla es táctil (o trackpad en "completa + trackpad"); el área inferior, trackpad.
  $effect(() => {
    if (phase.kind !== "connected" || !screenEl) return;
    const offs: (() => void)[] = [];
    const swipe3 = (dir: keyof typeof SWIPE3) => kb.shortcut(SWIPE3[dir]);
    if (layout === "full" && fullPointer === "trackpad") offs.push(trackpad(screenEl, pointer, { zoom: zoomer, swipe3 }));
    else offs.push(touchscreen(screenEl, pointer, { ...view, swipe3 }));
    if (padEl) offs.push(trackpad(padEl, pointer, { zoom: zoomer, swipe3 }));
    // Tocar el Mac no debe cerrar el teclado de iOS (blur), y mueve el cursor del Mac: el contexto del
    // autocorrector se reinicia.
    const keepFocus = (e: TouchEvent) => { e.preventDefault(); macRow?.reset(); };
    for (const el of [screenEl, padEl]) el?.addEventListener("touchstart", keepFocus, { passive: false });
    offs.push(() => { for (const el of [screenEl, padEl]) el?.removeEventListener("touchstart", keepFocus); });
    return () => offs.forEach((f) => f());
  });

  function retry() { session.stop(); session.start(); }
  function disconnect() { sheet = false; session.stop(); }
  async function forget() { session.stop(); onForget(); }

  const labels: Record<string, string> = {
    idle: "Desconectado",
    signaling: "Conectando con el servidor…",
    "waiting-host": "Esperando al Mac. ¿Está abierta la app MacBook Duo?",
    negotiating: "Conectando con el Mac…",
    authenticating: "Verificando este dispositivo…",
  };
  const denied: Record<string, string> = {
    "bad-code": "El código de emparejamiento venció o ya se usó. Genera uno nuevo en el Mac.",
    "unknown-device": "Este Mac ya no reconoce este dispositivo (¿lo revocaste?). Empareja de nuevo.",
    "bad-signature": "La firma de este dispositivo no es válida. Empareja de nuevo.",
    fingerprint: "La conexión no pasó la verificación de seguridad.",
    version: "La app del Mac y la del teléfono no son de la misma versión. Actualiza ambas.",
    timeout: "El Mac cortó porque la verificación tardó demasiado.",
  };
  const connected = $derived(phase.kind === "connected");
  const message = $derived(
    phase.kind === "denied" ? denied[phase.reason] ?? "El Mac rechazó la conexión."
    : phase.kind === "error" ? phase.message
    : labels[phase.kind] ?? "",
  );
</script>

<div class="stage" class:split={layout === "split"} class:row={landscape && layout === "split"}
  class:ios-open={iosOpen} class:docked={layout === "full" && (k2Visible || rowVisible)}
  style:height={iosOpen ? `${vvH}px` : null} style:bottom={iosOpen ? "auto" : "0"} style:top="{iosOpen ? vvTop : 0}px">
  <div class="screen" bind:this={screenEl} style:flex-basis={screenBasis}>
    <div class="surface" style:left="{content.x}px" style:top="{content.y}px" style:width="{content.w}px" style:height="{content.h}px"
      style:transform="translate({-zoom.px}px, {-zoom.py}px) scale({zoom.z})">
      <!-- svelte-ignore a11y_media_has_caption -->
      <video bind:this={video} playsinline muted autoplay class:visible={connected} onloadedmetadata={measure} onresize={measure}></video>
    </div>

    {#if connected && cursor.visible && content.w}
      <Cursor x={content.x + cursor.x * content.w * zoom.z - zoom.px} y={content.y + cursor.y * content.h * zoom.z - zoom.py} shape={cursor.shape} />
    {/if}
    {#if zoom.z > 1}
      <button class="zoom-badge" onpointerdown={(e) => e.stopPropagation()} onclick={() => (zoom = { z: 1, px: 0, py: 0 })}>
        {zoom.z.toFixed(1)}× · Restablecer
      </button>
    {/if}
    {#each rings as r (r.id)}<div class="ring" style:left="{r.x}px" style:top="{r.y}px"></div>{/each}
    <canvas bind:this={loupeEl} class="loupe" class:on={loupeAt} width={LOUPE * 3} height={LOUPE * 3}
      style:left="{(loupeAt?.x ?? 0) - LOUPE / 2}px" style:top="{Math.max((loupeAt?.y ?? 0) - LOUPE - 36, 4)}px"></canvas>

    {#if !connected}
      <div class="status">
        {#if phase.kind !== "denied" && phase.kind !== "error" && phase.kind !== "idle"}<div class="spinner"></div>{/if}
        <p>{message}</p>
        <p class="host">{pairing.hostName}</p>
        {#if phase.kind === "denied" && (phase.reason === "unknown-device" || phase.reason === "bad-code" || phase.reason === "bad-signature")}
          <button class="primary" onclick={forget}>Emparejar de nuevo</button>
        {:else if phase.kind === "denied" || phase.kind === "error" || phase.kind === "idle"}
          <button class="primary" onclick={retry}>Reintentar</button>
        {/if}
      </div>
    {/if}
  </div>

  {#if layout === "split"}
    <div class="deck">
      {#if connected && k2Visible}
        <div class="kbar">
          <button onclick={switchKb}>⌨︎ iPhone</button>
          <button onclick={() => (palette = true)}>⌘ Comandos</button>
          <span class="grow"></span>
          <button class:on={showPad} onclick={() => (showPad = !showPad)}>▭ Trackpad</button>
        </div>
        <div class="kbwrap" class:fill={!showPad}><MacKeyboard {kb} version={kbVersion} fill={!showPad} /></div>
      {/if}
      {#if connected && rowVisible}
        <MacRow bind:this={macRow} {kb} version={kbVersion} onPalette={() => (palette = true)} onSwitch={switchKb}
          onHide={hideKb} onBlur={iosClosed} padOn={showPad} onPad={() => (showPad = !showPad)} />
        {#if !iosOpen}<button class="open-ios" onclick={openIos}>Escribir con el teclado del iPhone</button>{/if}
      {/if}
      {#if showPad || (!k2Visible && !iosOpen)}<div class="pad" class:pad-small={iosOpen} bind:this={padEl}><span>Trackpad</span></div>{/if}
    </div>
  {:else if connected && (k2Visible || rowVisible)}
    <div class="dock">
      {#if k2Visible}
        <div class="kbar">
          <button onclick={switchKb}>⌨︎ iPhone</button>
          <button onclick={() => (palette = true)}>⌘ Comandos</button>
          <span class="grow"></span>
          <button class:on={showPad} onclick={() => (showPad = !showPad)}>▭ Trackpad</button>
          <button onclick={hideKb}>⌄</button>
        </div>
        <MacKeyboard {kb} version={kbVersion} />
        {#if showPad}<div class="pad dock-pad" bind:this={padEl}><span>Trackpad</span></div>{/if}
      {:else}
        {#if showPad}<div class="pad pad-small" bind:this={padEl}><span>Trackpad</span></div>{/if}
        <MacRow bind:this={macRow} {kb} version={kbVersion} onPalette={() => (palette = true)} onSwitch={switchKb} onHide={hideKb} onBlur={iosClosed}
          pointerMode={fullPointer} onPointer={() => (fullPointer = fullPointer === "touch" ? "trackpad" : "touch")}
          padOn={showPad} onPad={() => (showPad = !showPad)} />
      {/if}
    </div>
  {/if}

  {#if connected && layout === "full" && !kbOpenFull}
    <button class="kb-fab" onclick={toggleFullKb} aria-label="Teclado">⌨︎</button>
  {/if}
  {#if palette}
    <Palette onRun={(c) => kb.shortcut(c.keys)} onClose={() => (palette = false)} />
  {/if}

  <button class="pill" class:ok={connected} onclick={() => (sheet = !sheet)} aria-label="Ajustes y estado">
    <span class="dot"></span>{connected ? pairing.hostName : "Sin conexión"}
  </button>

  {#if sheet}
    <div class="sheet" role="dialog">
      <h2>{pairing.hostName}</h2>

      <div class="seg-label">Vista</div>
      <div class="seg">
        <button class:on={layout === "split"} onclick={() => (layout = "split")}>Dividida</button>
        <button class:on={layout === "full"} onclick={() => (layout = "full")}>Completa</button>
      </div>
      {#if layout === "full"}
        <div class="seg-label">Al tocar la pantalla</div>
        <div class="seg">
          <button class:on={fullPointer === "touch"} onclick={() => (fullPointer = "touch")}>Táctil</button>
          <button class:on={fullPointer === "trackpad"} onclick={() => (fullPointer = "trackpad")}>Trackpad</button>
        </div>
      {/if}

      <dl>
        <dt>Estado</dt><dd>{connected ? "Conectado" : message}</dd>
        {#if connected}
          <dt>Ruta</dt><dd>{stats.route ?? "—"}</dd>
          <dt>Ida y vuelta de red</dt><dd>{stats.rttMs != null ? `${Math.round(stats.rttMs)} ms` : "—"}</dd>
          <dt>Video</dt><dd>{stats.width ? `${stats.width}×${stats.height} · ${Math.round(stats.fps ?? 0)} fps` : "—"}</dd>
          <dt>Bitrate</dt><dd>{stats.kbps != null ? `${(stats.kbps / 1000).toFixed(1)} Mbps` : "—"}</dd>
        {/if}
      </dl>
      <div class="actions">
        {#if connected}<button onclick={disconnect}>Desconectar</button>{:else}<button onclick={retry}>Reconectar</button>{/if}
        <button class="danger" onclick={forget}>Olvidar este Mac</button>
        <button onclick={() => (sheet = false)}>Cerrar</button>
      </div>
    </div>
  {/if}
</div>

<style>
  .stage {
    position: fixed; left: 0; right: 0; top: 0; background: #000; overflow: hidden; display: flex; flex-direction: column;
    /* Abajo no se reserva la zona segura completa: el teclado y el trackpad pueden llegar casi al borde. */
    padding: env(safe-area-inset-top) env(safe-area-inset-right) 0 env(safe-area-inset-left);
  }
  .stage.row { flex-direction: row; }
  .screen {
    position: relative; flex: 0 0 100%; min-width: 0; min-height: 0; overflow: hidden;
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

  .deck { flex: 1; min-width: 0; min-height: 0; display: flex; padding: 10px; background: #0b0b0c; border-top: 1px solid #1f1f22; }
  .row .deck { border-top: 0; border-left: 1px solid #1f1f22; }
  .deck { flex-direction: column; gap: 6px; padding-bottom: calc(env(safe-area-inset-bottom) * .45 + 4px); }
  .dock-pad { margin: 6px 6px 0; flex: 0 0 150px; height: 150px; }
  /* Con el teclado de iOS abierto o un teclado acoplado, la pantalla toma el espacio que quede. */
  .docked .screen, .ios-open .screen { flex: 1 1 0 !important; }
  .ios-open .deck { flex: 0 0 auto; padding: 0; }
  /* Con el teclado de iOS arriba, el trackpad (si está activo) queda como una franja: sirve para el hover. */
  .pad.pad-small { flex: 0 0 96px; height: 96px; min-height: 0; margin: 6px 6px 0; }
  .row .deck { padding-top: 10px; }
  .dock { flex: 0 0 auto; background: #0b0b0c; border-top: 1px solid #1f1f22; padding-bottom: calc(env(safe-area-inset-bottom) * .45 + 4px); }
  /* Con el teclado de iOS arriba, la zona segura inferior la ocupa el teclado: sin relleno extra. */
  .ios-open .dock { padding-bottom: 0; }
  .kbar { display: flex; gap: 6px; padding: 0 4px; }
  .kbar button { padding: 5px 10px; font-size: 13px; font-weight: 500; border-radius: 8px; background: #1f1f22; color: var(--text-2); }
  .kbar .grow { flex: 1; }
  .kbar button.on { background: #0a84ff33; color: #64b5ff; }
  .kbwrap { flex: 0 0 auto; }
  .kbwrap.fill { flex: 1 1 0; min-height: 0; }
  .open-ios { margin: 4px; padding: 10px; font-size: 14px; background: #1f1f22; color: var(--text-2); }
  .kb-fab {
    position: absolute; right: calc(env(safe-area-inset-right) + 14px); bottom: calc(env(safe-area-inset-bottom) + 14px); z-index: 5;
    width: 48px; height: 48px; padding: 0; border-radius: 50%; font-size: 22px;
    background: rgba(30, 30, 32, .78); backdrop-filter: blur(20px); -webkit-backdrop-filter: blur(20px);
  }
  .pad {
    flex: 1; min-height: 110px; border-radius: 14px; background: linear-gradient(#1b1b1e, #161618); box-shadow: inset 0 0 0 1px rgba(255, 255, 255, .06);
    display: grid; place-items: center; touch-action: none; -webkit-user-select: none; user-select: none; -webkit-touch-callout: none;
  }
  .pad span { color: var(--text-3); font-size: 13px; letter-spacing: .04em; pointer-events: none; }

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
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--yellow); }
  .pill.ok .dot { background: var(--green); }

  .sheet {
    position: absolute; top: calc(env(safe-area-inset-top) + 48px); right: calc(env(safe-area-inset-right) + 10px); z-index: 6;
    width: min(340px, calc(100vw - 20px)); max-height: calc(100vh - 70px); overflow: auto; padding: 16px; border-radius: 18px;
    background: rgba(30, 30, 32, .9); backdrop-filter: blur(30px) saturate(1.8); -webkit-backdrop-filter: blur(30px) saturate(1.8);
    box-shadow: 0 10px 40px rgba(0, 0, 0, .5);
  }
  .sheet h2 { font-size: 16px; margin: 0 0 10px; }
  .seg-label { font-size: 12px; color: var(--text-3); margin: 10px 0 6px; }
  .seg { display: flex; background: var(--bg-3); border-radius: 10px; padding: 2px; }
  .seg button { flex: 1; padding: 7px 0; font-size: 14px; border-radius: 8px; background: transparent; color: var(--text-2); }
  .seg button.on { background: #636366; color: var(--text-1); }
  dl { display: grid; grid-template-columns: auto 1fr; gap: 6px 12px; margin: 14px 0; font-size: 13.5px; }
  dt { color: var(--text-3); }
  dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .actions { display: flex; flex-direction: column; gap: 8px; }
  .danger { color: var(--red); }
</style>
