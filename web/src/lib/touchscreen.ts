// P2. Pantalla táctil: se usa como una pantalla de teléfono, con los gestos de varios dedos del trackpad.
// (Decisión de Sebastián tras probar E2; reemplaza la tabla anterior de diseno.md § Pantalla táctil.)
//
//   Como un teléfono (1 dedo):
//     tap: clic donde se toca (inmediato) · tap-tap(-tap): doble/triple clic
//     deslizar: mueve la vista ampliada (no toca el Mac)
//     mantener ~350 ms y mover: seleccionar / arrastrar (con lupa)
//     mantener y soltar sin mover: clic secundario (como el menú del toque largo en iOS)
//     pellizcar: zoom de la vista
//   Como un trackpad (2+ dedos):
//     2 dedos: tap = clic secundario · deslizar = scroll de la ventana (con inercia; horizontal = atrás/adelante)
//     3–4 dedos: escritorios, Mission Control… (E5)
import { Momentum, PINCH_RATIO, Velocity, twoFingers, type Pointer, type Zoom } from "./pointer";
import { local, stageSize } from "./coords";

/** Coordenadas del toque en el escenario (que puede estar girado; ver coords.ts). */
const X = (e: PointerEvent) => local(e.clientX, e.clientY).x;
const Y = (e: PointerEvent) => local(e.clientX, e.clientY).y;

const SLOP = 10;             // px: moverse más que esto ya no es un tap
const HOLD_MS = 350;
const MULTI_TAP_MS = 300;
const MULTI_TAP_RADIUS = 22;
const EDGE = 24;              // cerca del borde de la pantalla, iOS tiene sus gestos

export interface TouchscreenView {
  /** Posición normalizada en la pantalla del Mac, o null si cae fuera del video. */
  map(x: number, y: number): { x: number; y: number } | null;
  /** Puntos del Mac por px CSS del video (para que el contenido siga exactamente al dedo). */
  ptPerPx(): number;
  loupe(at: { x: number; y: number } | null): void;
  ring(x: number, y: number): void;
  zoom: Zoom;
  /** Deslizar con 3 dedos (dirección del movimiento de los dedos). */
  swipe3?(dir: "left" | "right" | "up" | "down"): void;
}

/** Dirección de un deslizamiento, o null si fue muy corto. */
export function swipeDir(dx: number, dy: number, min = 50): "left" | "right" | "up" | "down" | null {
  if (Math.hypot(dx, dy) < min) return null;
  return Math.abs(dx) > Math.abs(dy) ? (dx < 0 ? "left" : "right") : dy < 0 ? "up" : "down";
}

export function centroidOf(pts: Iterable<{ x: number; y: number }>) {
  let x = 0, y = 0, n = 0;
  for (const p of pts) { x += p.x; y += p.y; n++; }
  return { x: x / (n || 1), y: y / (n || 1) };
}

interface Touch { id: number; x: number; y: number; sx: number; sy: number }

type Mode = "idle" | "ignored" | "pending" | "pan" | "held" | "drag" | "two" | "three";

export function touchscreen(el: HTMLElement, pointer: Pointer, view: TouchscreenView) {
  const touches = new Map<number, Touch>();
  const vel = new Velocity();
  const momentum = new Momentum();

  let mode: Mode = "idle";
  let downAt = 0;
  let afterTap = false;
  let lastTap = { t: 0, x: 0, y: 0, clicks: 0 };
  let holdTimer: ReturnType<typeof setTimeout> | null = null;

  // 2 dedos
  let twoKind: "scroll" | "pinch" | null = null;
  let d0 = 0, dPrev = 0;
  let c0 = { x: 0, y: 0 }, cPrev = { x: 0, y: 0 };
  let c3 = { x: 0, y: 0 };

  const nearEdge = (x: number, y: number) =>
    x < EDGE || y < EDGE || x > stageSize().w - EDGE || y > stageSize().h - EDGE;

  const moveCursorTo = (cx: number, cy: number) => {
    const p = view.map(cx, cy);
    if (p) pointer.moveTo(p.x, p.y);
    return p;
  };

  const clearHold = () => { if (holdTimer) { clearTimeout(holdTimer); holdTimer = null; } };

  const reset = () => {
    clearHold();
    view.loupe(null);
    mode = "idle";
    twoKind = null;
    afterTap = false;
  };

  const down = (e: PointerEvent) => {
    if (e.pointerType === "mouse" && e.button !== 0) return;
    e.preventDefault();
    el.setPointerCapture(e.pointerId);
    momentum.stop();
    const now = performance.now();
    const t: Touch = { id: e.pointerId, x: X(e), y: Y(e), sx: X(e), sy: Y(e) };
    touches.set(e.pointerId, t);

    if (touches.size === 1) {
      if (nearEdge(X(e), Y(e)) || !view.map(X(e), Y(e))) { mode = "ignored"; return; }
      mode = "pending";
      downAt = now;
      afterTap = now - lastTap.t < MULTI_TAP_MS &&
        Math.hypot(X(e) - lastTap.x, Y(e) - lastTap.y) < MULTI_TAP_RADIUS;
      holdTimer = setTimeout(() => {
        holdTimer = null;
        if (mode !== "pending") return;
        // Toque largo: lupa para apuntar; moverse arrastra, soltar quieto es clic secundario.
        mode = "held";
        moveCursorTo(t.x, t.y);
        view.loupe({ x: t.x, y: t.y });
      }, HOLD_MS);
      return;
    }

    // Un segundo dedo antes del toque largo (o mientras se movía la vista) lo vuelve un gesto de 2 dedos.
    // Durante una selección o un arrastre, en cambio, se ignora.
    if (touches.size === 2 && (mode === "pending" || mode === "pan")) {
      clearHold();
      mode = "two";
      twoKind = null;
      downAt = now;
      const f = twoFingers(touches.values());
      d0 = dPrev = f.d;
      c0 = cPrev = { x: f.cx, y: f.cy };
      vel.reset();
      vel.add(f.cx, f.cy, now);
      return;
    }
    // Un tercer dedo antes de decidir el gesto de dos: gestos de 3 dedos (escritorios, Mission Control).
    if (touches.size === 3 && mode === "two" && !twoKind) {
      mode = "three";
      c3 = centroidOf(touches.values());
    }
  };

  const move = (e: PointerEvent) => {
    const t = touches.get(e.pointerId);
    if (!t) return;
    e.preventDefault();
    const px = t.x, py = t.y;
    t.x = X(e); t.y = Y(e);
    const now = performance.now();

    switch (mode) {
      case "pending":
        if (Math.hypot(t.x - t.sx, t.y - t.sy) <= SLOP) return;
        clearHold();
        mode = "pan";
        view.zoom.pan(t.x - t.sx, t.y - t.sy);
        return;
      case "pan":
        view.zoom.pan(t.x - px, t.y - py);
        return;
      case "held":
        if (Math.hypot(t.x - t.sx, t.y - t.sy) <= SLOP) return;
        // Seleccionar / arrastrar desde donde empezó el toque largo.
        mode = "drag";
        moveCursorTo(t.sx, t.sy);
        pointer.button("left", true, 1);
        moveCursorTo(t.x, t.y);
        view.loupe({ x: t.x, y: t.y });
        return;
      case "drag":
        moveCursorTo(t.x, t.y);
        view.loupe({ x: t.x, y: t.y });
        return;
      case "two": {
        if (touches.size !== 2) return; // 3+ dedos: E5
        const f = twoFingers(touches.values());
        const dx = f.cx - cPrev.x, dy = f.cy - cPrev.y;
        cPrev = { x: f.cx, y: f.cy };
        vel.add(f.cx, f.cy, now);
        const k = view.ptPerPx();
        if (!twoKind) {
          // Se decide una vez: pellizco si cambia la distancia entre los dedos; si se deslizan, scroll.
          if (d0 && Math.abs(f.d / d0 - 1) > PINCH_RATIO) { twoKind = "pinch"; dPrev = f.d; return; }
          if (Math.hypot(f.cx - c0.x, f.cy - c0.y) <= SLOP) return;
          twoKind = "scroll";
          moveCursorTo(f.cx, f.cy); // macOS manda el scroll a la ventana bajo el cursor
          pointer.scroll((f.cx - c0.x) * k, (f.cy - c0.y) * k, "began");
          return;
        }
        if (twoKind === "pinch") {
          view.zoom.pinch(dPrev ? f.d / dPrev : 1, f.cx, f.cy, dx, dy);
          dPrev = f.d;
        } else {
          pointer.scroll(dx * k, dy * k, "changed");
        }
        return;
      }
    }
  };

  const up = (e: PointerEvent) => {
    const t = touches.get(e.pointerId);
    if (!t) return;
    touches.delete(e.pointerId);
    e.preventDefault();
    const now = performance.now();
    if (touches.size > 0) return; // se resuelve al levantar el último dedo
    clearHold();

    switch (mode) {
      case "three": {
        const c = centroidOf([...touches.values(), t]);
        const dir = swipeDir(t.x - t.sx, t.y - t.sy) ?? swipeDir(c.x - c3.x, c.y - c3.y);
        if (dir) view.swipe3?.(dir);
        break;
      }
      case "pending": {
        // Tap: clic inmediato donde se tocó. El 2º y 3er tap seguidos suben el contador de clics.
        if (moveCursorTo(t.sx, t.sy)) {
          const clicks = afterTap ? Math.min(lastTap.clicks + 1, 3) : 1;
          pointer.click("left", clicks);
          lastTap = { t: now, x: t.sx, y: t.sy, clicks };
          view.ring(t.sx, t.sy);
        }
        break;
      }
      case "held":
        // Toque largo sin moverse: menú contextual, como en iOS.
        if (moveCursorTo(t.sx, t.sy)) { pointer.click("right"); view.ring(t.sx, t.sy); }
        break;
      case "drag":
        pointer.button("left", false);
        break;
      case "two":
        if (twoKind === "pinch") {
          view.zoom.end();
        } else if (twoKind === "scroll") {
          pointer.scroll(0, 0, "ended");
          const v = vel.get(), k = view.ptPerPx();
          momentum.start(v.vx * k, v.vy * k, (dx, dy) => pointer.scroll(dx, dy, "momentum"));
        } else if (now - downAt < 350) {
          // Tap con dos dedos: clic secundario en el punto medio.
          if (moveCursorTo(c0.x, c0.y)) { pointer.click("right"); view.ring(c0.x, c0.y); }
        }
        break;
    }
    if (mode !== "pending") lastTap = { t: 0, x: 0, y: 0, clicks: 0 };
    reset();
  };

  const cancel = (e: PointerEvent) => {
    touches.delete(e.pointerId);
    if (touches.size) return;
    if (mode === "drag") pointer.button("left", false);
    if (mode === "two" && twoKind === "scroll") pointer.scroll(0, 0, "ended");
    if (mode === "two" && twoKind === "pinch") view.zoom.end();
    reset();
  };

  el.addEventListener("pointerdown", down);
  el.addEventListener("pointermove", move);
  el.addEventListener("pointerup", up);
  el.addEventListener("pointercancel", cancel);
  return () => {
    clearHold();
    momentum.stop();
    el.removeEventListener("pointerdown", down);
    el.removeEventListener("pointermove", move);
    el.removeEventListener("pointerup", up);
    el.removeEventListener("pointercancel", cancel);
  };
}
