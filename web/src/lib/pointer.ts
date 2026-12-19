// Estado del puntero del Mac visto desde el teléfono: posición prevista, forma y envío de eventos.
// El cursor se dibuja aquí con la posición que nosotros mismos mandamos (sin esperar al video, ~100 ms);
// el Host solo corrige cuando el cursor se movió por otro lado (protocolo.md §3, `cursor`).
import type { ButtonB, Cursor, DisplayState, ScrollPhase } from "./protocol.gen";
import type { Session } from "./session";

export class Pointer {
  /** Tamaño de la pantalla del Mac en puntos (los deltas van en puntos). */
  pt = { w: 1440, h: 900 };
  x = 0.5;
  y = 0.5;
  shape = "arrow";
  /** Cómo se movió por última vez: la vista con zoom sigue al cursor solo si no lo puso el dedo. */
  lastKind: "relative" | "absolute" | "remote" = "remote";
  /** Se incrementa con cada cambio: la vista lo observa para redibujar el cursor. */
  version = 0;
  onChange: () => void = () => {};
  /** Cada botón apretado o soltado (la vista lo usa para confirmar el clic visualmente). */
  onButton: (b: ButtonB, down: boolean) => void = () => {};

  private lastLocal = 0;
  private held = new Set<ButtonB>();

  constructor(private session: Session) {}

  display(d: DisplayState) {
    this.pt = { w: d.pt.w, h: d.pt.h };
    this.changed();
  }

  /** Aviso del Host. La posición se ignora si acabamos de mover el cursor (sería un eco atrasado). */
  remote(c: Cursor) {
    this.shape = c.shape;
    if (performance.now() - this.lastLocal > 400) { this.x = c.x; this.y = c.y; this.lastKind = "remote"; }
    this.changed();
  }

  /** Movimiento relativo, en puntos del Mac (trackpad). */
  moveBy(dx: number, dy: number) {
    if (!dx && !dy) return;
    this.x = clamp(this.x + dx / this.pt.w, 0, 1 - 1 / this.pt.w);
    this.y = clamp(this.y + dy / this.pt.h, 0, 1 - 1 / this.pt.h);
    this.lastKind = "relative";
    this.local();
    this.session.sendMotion({ t: "move", dx, dy });
  }

  /** Posición absoluta normalizada (pantalla táctil). */
  moveTo(x: number, y: number) {
    this.x = clamp(x, 0, 1);
    this.y = clamp(y, 0, 1);
    this.lastKind = "absolute";
    this.local();
    this.session.sendMotion({ t: "moveTo", x: this.x, y: this.y });
  }

  /** Antes de cada botón: el canal motion pierde paquetes, y un clic nunca debe caer desfasado. */
  sync() {
    this.session.sendInput({ t: "pointer.sync", x: this.x, y: this.y });
  }

  button(b: ButtonB, down: boolean, clicks = 1) {
    if (down) { this.sync(); this.held.add(b); } else this.held.delete(b);
    this.session.sendInput({ t: "button", b, down, clicks });
    this.onButton(b, down);
  }

  click(b: ButtonB = "left", clicks = 1) {
    this.button(b, true, clicks);
    this.button(b, false, clicks);
  }

  isHeld(b: ButtonB) { return this.held.has(b); }

  /** dx, dy: cuánto se mueve el contenido, en puntos del Mac (sigue al dedo). */
  scroll(dx: number, dy: number, phase: ScrollPhase) {
    this.session.sendMotion({ t: "scroll", dx, dy, phase });
  }

  releaseAll() {
    this.held.clear();
    this.session.sendInput({ t: "release.all" });
  }

  private local() {
    this.lastLocal = performance.now();
    this.changed();
  }

  private changed() {
    this.version++;
    this.onChange();
  }
}

/** Zoom local de la vista (no del Mac): pellizcar agranda la imagen en el teléfono. */
export interface Zoom {
  /** factor: escala relativa a la actual. cx, cy: punto fijo (px de cliente); sin él, el cursor.
   *  dx, dy: desplazamiento de los dedos, para mover la vista mientras se pellizca. */
  pinch(factor: number, cx?: number, cy?: number, dx?: number, dy?: number): void;
  /** Mover la vista ampliada (px de cliente; positivo = el contenido sigue al dedo). */
  pan(dx: number, dy: number): void;
  end(): void;
  level(): number;
}

/** Distancia entre los dos primeros dedos y su centro. */
export function twoFingers(pts: Iterable<{ x: number; y: number }>) {
  const [a, b] = [...pts];
  if (!a || !b) return { d: 0, cx: a?.x ?? 0, cy: a?.y ?? 0 };
  return { d: Math.hypot(a.x - b.x, a.y - b.y), cx: (a.x + b.x) / 2, cy: (a.y + b.y) / 2 };
}

/** Umbral para decidir que dos dedos están pellizcando y no deslizando. */
export const PINCH_RATIO = 0.08;

export const clamp = (v: number, lo: number, hi: number) => Math.min(Math.max(v, lo), hi);

/** Velocidad de un dedo a partir de las muestras de los últimos ~100 ms (en unidades/ms). */
export class Velocity {
  private samples: { t: number; x: number; y: number }[] = [];

  reset() { this.samples = []; }

  add(x: number, y: number, t = performance.now()) {
    this.samples.push({ t, x, y });
    while (this.samples.length > 2 && t - this.samples[0].t > 100) this.samples.shift();
  }

  get(): { vx: number; vy: number } {
    const s = this.samples;
    if (s.length < 2) return { vx: 0, vy: 0 };
    const a = s[0], b = s[s.length - 1];
    // Si el dedo se quedó quieto antes de soltar, no hay inercia.
    if (performance.now() - b.t > 60) return { vx: 0, vy: 0 };
    const dt = Math.max(b.t - a.t, 8);
    return { vx: (b.x - a.x) / dt, vy: (b.y - a.y) / dt };
  }
}

/** Inercia de scroll con fricción exponencial, parecida a la de iOS/macOS. */
export class Momentum {
  private raf = 0;

  /** v en puntos/ms. step recibe el desplazamiento de cada cuadro. */
  start(vx: number, vy: number, step: (dx: number, dy: number) => void) {
    this.stop();
    const speed = Math.hypot(vx, vy);
    if (speed < 0.15) return;
    const tau = 325; // ms; misma constante que usa UIScrollView para "normal"
    let last = performance.now();
    const tick = (now: number) => {
      const dt = Math.min(now - last, 34);
      last = now;
      const decay = Math.exp(-dt / tau);
      const dx = vx * tau * (1 - decay), dy = vy * tau * (1 - decay);
      vx *= decay; vy *= decay;
      if (Math.hypot(vx, vy) < 0.02) { this.raf = 0; return; }
      step(dx, dy);
      this.raf = requestAnimationFrame(tick);
    };
    this.raf = requestAnimationFrame(tick);
  }

  stop() {
    if (this.raf) cancelAnimationFrame(this.raf);
    this.raf = 0;
  }

  get active() { return this.raf !== 0; }
}
