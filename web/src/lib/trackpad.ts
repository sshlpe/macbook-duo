// P1. Trackpad relativo (diseno.md § Puntero): el dedo mueve el cursor como en un MacBook.
//   1 dedo: mover (con aceleración) · tap: clic · tap-tap: doble clic · tap y luego arrastrar: arrastre
//           mantener quieto ~0,35 s: botón apretado (luego mover = arrastrar, soltar = soltar el botón)
//           arrastrando, un segundo dedo puede "remar": el primero sostiene el clic y el otro mueve el cursor
//           en pasadas cortas (apoyar, deslizar, levantar, repetir); el botón se suelta al levantar todos.
//   2 dedos: tap = clic secundario · deslizar = scroll con inercia · pellizcar = zoom (si se pasa opts.zoom)
// Se usa en el área de trackpad (sin zoom) y, si se elige en ajustes, sobre la pantalla misma (con zoom).
// 3 y 4 dedos son E5.
import { Momentum, Velocity, twoFingers, type Pointer, type Zoom } from "./pointer";
import { DECIDE_PX, PINCH_VS_TRAVEL, swipeDir } from "./touchscreen";
import { local, stageSize } from "./coords";

/** Coordenadas del toque en el escenario (que puede estar girado; ver coords.ts). */
const X = (e: PointerEvent) => local(e.clientX, e.clientY).x;
const Y = (e: PointerEvent) => local(e.clientX, e.clientY).y;

const TAP_MS = 250;        // un tap dura menos que esto
const TAP_SLOP = 8;        // y se mueve menos que esto (px CSS)
const MULTI_TAP_MS = 300;  // ventana para doble/triple clic
const TAP_DRAG_MS = 450;   // ventana para tap y luego arrastrar
const HOLD_MS = 350;       // dedo quieto este tiempo: botón apretado
const TWO_FINGER_JOIN_MS = 120;

interface Touch { id: number; x: number; y: number; sx: number; sy: number }

export function trackpad(el: HTMLElement, pointer: Pointer,
  opts: { scrollScale?: number; zoom?: Zoom; swipe3?: (dir: "left" | "right" | "up" | "down") => void;
    /** Se consulta al apoyar el primer dedo: "move" = ese toque solo mueve el cursor (ni clic ni botón apretado);
     *  "drag" = ya venía sosteniendo, el botón se aprieta de inmediato. */
    start?: () => "move" | "drag" | undefined } = {}) {
  const touches = new Map<number, Touch>();
  const vel = new Velocity();
  const momentum = new Momentum();
  const scrollScale = opts.scrollScale ?? 1.4;

  let mode: "idle" | "move" | "drag" | "two" | "three" = "idle";
  let downAt = 0;
  let moved = 0;
  let maxFingers = 0;
  let lastTap = { t: 0, clicks: 0 };
  let tapDrag = false;   // este toque empezó justo después de un tap: si se mueve, arrastra
  let onlyMove = false;
  let anchorId = -1;     // en arrastre: el dedo que sostiene el clic (se ignora mientras otro dedo rema)
  let scrolling = false;
  let twoKind: "scroll" | "pinch" | null = null;
  let d0 = 0, dPrev = 0;
  let c0 = { x: 0, y: 0 };

  const centroid = () => {
    let x = 0, y = 0;
    for (const t of touches.values()) { x += t.x; y += t.y; }
    return { x: x / touches.size, y: y / touches.size };
  };

  /** Aceleración: los movimientos lentos son precisos y los rápidos cruzan la pantalla. */
  const gain = (dx: number, dy: number, dt: number) => {
    const speed = Math.hypot(dx, dy) / Math.max(dt, 1); // px/ms
    // Referencia fija: el lado corto del escenario (= ancho del trackpad en vertical, donde se calibró). Con el
    // ancho del propio trackpad, en horizontal (trackpad angosto al lado del video) la ganancia salía 3–4× mayor.
    const { w, h } = stageSize();
    const base = pointer.pt.w / Math.max(Math.min(w, h), 1) * 0.55; // ~media pantalla por pasada lenta
    // Con la vista ampliada, el cursor avanza lo mismo en el teléfono: más zoom, más precisión en el Mac.
    return (base * Math.min(1 + speed * 1.6, 4.5)) / (opts.zoom?.level() ?? 1);
  };

  let lastMoveT = 0;
  let holdTimer: ReturnType<typeof setTimeout> | null = null;
  const clearHold = () => { if (holdTimer) clearTimeout(holdTimer); holdTimer = null; };

  const down = (e: PointerEvent) => {
    if (e.pointerType === "mouse" && e.button !== 0) return;
    el.setPointerCapture(e.pointerId);
    e.preventDefault();
    momentum.stop();
    const t: Touch = { id: e.pointerId, x: X(e), y: Y(e), sx: X(e), sy: Y(e) };
    touches.set(e.pointerId, t);
    maxFingers = Math.max(maxFingers, touches.size);
    const now = performance.now();

    if (touches.size === 1) {
      mode = "move";
      downAt = now;
      moved = 0;
      maxFingers = 1;
      lastMoveT = now;
      const start = opts.start?.();
      onlyMove = start === "move";
      tapDrag = !start && now - lastTap.t < TAP_DRAG_MS;
      clearHold();
      if (start === "drag") {
        mode = "drag";
        anchorId = e.pointerId;
        pointer.button("left", true, 1);
      } else if (!onlyMove) holdTimer = setTimeout(() => {
        holdTimer = null;
        if (mode === "move" && touches.size === 1 && moved < TAP_SLOP) {
          mode = "drag";
          anchorId = e.pointerId;
          pointer.button("left", true, 1);
        }
      }, HOLD_MS);
    } else if (touches.size === 2 && mode !== "drag" && (clearHold(), true) && (now - downAt < TWO_FINGER_JOIN_MS || moved < TAP_SLOP)) {
      mode = "two";
      scrolling = false;
      twoKind = null;
      d0 = dPrev = twoFingers(touches.values()).d;
      vel.reset();
      c0 = centroid();
      vel.add(c0.x, c0.y, now);
    } else if (touches.size === 3 && mode === "two" && !scrolling && twoKind !== "pinch") {
      mode = "three";

    }
  };

  const move = (e: PointerEvent) => {
    const t = touches.get(e.pointerId);
    if (!t) return;
    e.preventDefault();
    const now = performance.now();
    if (mode === "three") return;
    if (mode === "two") {
      const before = centroid();
      t.x = X(e); t.y = Y(e);
      const after = centroid();
      const dx = after.x - before.x, dy = after.y - before.y;
      moved += Math.hypot(dx, dy);
      vel.add(after.x, after.y, now);
      const { d } = twoFingers(touches.values());
      if (!twoKind) {
        if (opts.zoom) {
          // Con zoom se decide una vez y con el mismo criterio que la pantalla táctil (ver touchscreen.ts).
          if (touches.size !== 2) return;
          const tx = after.x - c0.x, ty = after.y - c0.y;
          const travel = Math.hypot(tx, ty), spread = Math.abs(d - d0);
          if (Math.max(travel, spread) < DECIDE_PX) return;
          if (spread >= 8 && spread > travel * PINCH_VS_TRAVEL) { twoKind = "pinch"; dPrev = d; return; }
          twoKind = "scroll";
          pointer.scroll(tx * scrollScale, ty * scrollScale, "began"); // incluye lo recorrido mientras se decidía
          scrolling = true;
          return;
        }
        if (moved < 4) return;
        twoKind = "scroll";
      }
      if (twoKind === "pinch") {
        if (touches.size !== 2) return; // se levantó un dedo: la distancia ya no vale
        if (dPrev) opts.zoom!.pinch(d / dPrev); // centrado en el cursor, como el zoom de macOS
        dPrev = d;
        return;
      }
      pointer.scroll(dx * scrollScale, dy * scrollScale, scrolling ? "changed" : "began");
      scrolling = true;
      return;
    }
    // Arrastrando con más de un dedo: mueve cualquier dedo menos el que sostiene el clic (que puede temblar).
    // Fuera del arrastre, solo un dedo mueve el cursor.
    const rowing = mode === "drag" && touches.size > 1 && e.pointerId !== anchorId;
    if (!rowing && (touches.size > 1 || (mode !== "move" && mode !== "drag"))) { t.x = X(e); t.y = Y(e); return; }
    const dx = X(e) - t.x, dy = Y(e) - t.y;
    t.x = X(e); t.y = Y(e);
    moved += Math.hypot(dx, dy);
    if (moved >= TAP_SLOP) clearHold();
    if (tapDrag && mode === "move" && moved > TAP_SLOP / 2) {
      // Tap y enseguida arrastrar: igual que "arrastrar con toque" del trackpad del Mac.
      mode = "drag";
      anchorId = e.pointerId;
      pointer.button("left", true, 1);
    }
    const g = gain(dx, dy, now - lastMoveT);
    lastMoveT = now;
    pointer.moveBy(dx * g, dy * g);
  };

  const up = (e: PointerEvent) => {
    const last = touches.get(e.pointerId);
    if (!last || !touches.delete(e.pointerId)) return;
    e.preventDefault();
    clearHold();
    const now = performance.now();
    // Si se levanta el dedo que sostenía el clic y otro sigue apoyado, ese pasa a sostenerlo.
    if (e.pointerId === anchorId && touches.size > 0) anchorId = touches.keys().next().value!;
    if (touches.size > 0) return; // se decide cuando se levantan todos los dedos

    if (mode === "three") {
      // Cada dedo recorre lo mismo: basta con el último en levantarse.
      const dir = swipeDir(X(e) - last.sx, Y(e) - last.sy);
      if (dir) opts.swipe3?.(dir);
      mode = "idle";
      return;
    }
    const isTap = !onlyMove && now - downAt < TAP_MS + (maxFingers > 1 ? 100 : 0) && moved < TAP_SLOP;
    if (mode === "drag") {
      pointer.button("left", false);
      lastTap = { t: 0, clicks: 0 };
    } else if (mode === "two") {
      if (twoKind === "pinch") {
        opts.zoom?.end();
      } else if (scrolling) {
        pointer.scroll(0, 0, "ended");
        const v = vel.get();
        momentum.start(v.vx * scrollScale, v.vy * scrollScale, (dx, dy) => pointer.scroll(dx, dy, "momentum"));
      } else if (isTap) {
        pointer.click("right");
      }
    } else if (isTap && maxFingers === 1) {
      const clicks = now - lastTap.t < MULTI_TAP_MS ? Math.min(lastTap.clicks + 1, 3) : 1;
      pointer.click("left", clicks);
      lastTap = { t: now, clicks };
    }
    mode = "idle";
    tapDrag = false;
    anchorId = -1;
    scrolling = false;
    twoKind = null;
  };

  const cancel = (e: PointerEvent) => {
    touches.delete(e.pointerId);
    clearHold();
    if (touches.size === 0) {
      if (mode === "drag") pointer.button("left", false);
      if (scrolling) pointer.scroll(0, 0, "ended");
      if (twoKind === "pinch") opts.zoom?.end();
      twoKind = null;
      mode = "idle";
      anchorId = -1;
      scrolling = false;
    } else if (e.pointerId === anchorId) {
      anchorId = touches.keys().next().value!;
    }
  };

  // Dedos fantasma: si iOS no manda pointerup ni pointercancel (el sistema se quedó con el toque), el dedo
  // seguía en `touches` y el siguiente toque de un dedo contaba como dos (scroll pegado). Cuando iOS dice que
  // ya no queda ningún dedo sobre el trackpad, lo que siga en `touches` es fantasma. Se espera un poco porque
  // pointerup puede llegar después de touchend.
  let ghostT: ReturnType<typeof setTimeout> | undefined;
  const touchEnd = (e: TouchEvent) => {
    if (e.targetTouches.length > 0) return;
    clearTimeout(ghostT);
    ghostT = setTimeout(() => {
      if (!touches.size) return;
      for (const id of [...touches.keys()]) cancel({ pointerId: id } as PointerEvent);
    }, 80);
  };
  const lost = (e: PointerEvent) => { if (touches.has(e.pointerId)) cancel(e); };

  el.addEventListener("pointerdown", down);
  el.addEventListener("pointermove", move);
  el.addEventListener("pointerup", up);
  el.addEventListener("pointercancel", cancel);
  el.addEventListener("lostpointercapture", lost);
  el.addEventListener("touchend", touchEnd, { passive: true });
  el.addEventListener("touchcancel", touchEnd, { passive: true });
  return () => {
    momentum.stop();
    clearHold();
    // Al cambiar de modo o de layout a mitad de un gesto, nada queda apretado en el computador.
    if (mode === "drag") pointer.button("left", false);
    if (scrolling) pointer.scroll(0, 0, "ended");
    el.removeEventListener("pointerdown", down);
    el.removeEventListener("pointermove", move);
    el.removeEventListener("pointerup", up);
    el.removeEventListener("pointercancel", cancel);
    el.removeEventListener("lostpointercapture", lost);
    el.removeEventListener("touchend", touchEnd);
    el.removeEventListener("touchcancel", touchEnd);
    clearTimeout(ghostT);
  };
}
