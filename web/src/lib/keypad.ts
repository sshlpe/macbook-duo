// P4. Teclado como trackpad: mantener una letra y mover el dedo convierte el teclado en trackpad.
// El teclado (MacKeyboard) decide qué toques no son teclas y los pasa aquí. Hay dos formas de gesto:
//
//   Con un dedo ya apoyado (el que venía de la letra), ese mueve el cursor y los demás son los botones:
//     tocar con otro: clic (dos veces, doble clic) · tocar con otros dos: clic secundario
//     mantener otro ~0,35 s: botón apretado; mover cualquiera de los dos arrastra
//     un dedo quieto y el otro moviéndose: también arrastra (el quieto sostiene el clic; el otro puede remar)
//     los dos moviéndose juntos: scroll
//   Sin ninguno apoyado (tocar donde se levantó el dedo): los gestos de siempre de trackpad.ts.
//
// El movimiento, el scroll y la inercia son los de trackpad.ts, que recibe toques ya armados.
import { trackpad } from "./trackpad";
import type { Pointer } from "./pointer";

type Swipe3 = (dir: "left" | "right" | "up" | "down") => void;
type At = { pointerId: number; clientX: number; clientY: number };
/** x0, y0: dónde estaba cuando se apoyó el último dedo (para saber cuál se mueve y cuál está quieto). */
interface Finger { x: number; y: number; x0: number; y0: number }

const HOLD_MS = 350;       // otro dedo quieto este tiempo: botón apretado
const TAP_MS = 350;
const MULTI_TAP_MS = 350;
const MOVE_PX = 8;         // con esto un dedo "se está moviendo"
const TOGETHER_PX = 4;     // y con esto el otro lo acompaña (scroll)
const VIRTUAL = -1;        // el dedo que ve trackpad.ts: suma lo que se mueven los de verdad

export class KeyPad {
  private on = new Map<string, (e: never) => void>();
  private moveOnly = false;
  private stop: () => void;

  private fingers = new Map<number, Finger>();
  /** raw: los toques van tal cual a trackpad.ts. free: mueve el cursor. wait: hay otro dedo y no se sabe para qué.
   *  drag: botón apretado; lo sostiene `anchor`. */
  private mode: "idle" | "raw" | "free" | "wait" | "drag" = "idle";
  private first = 0;
  private anchor = 0;
  private v = { x: 0, y: 0 };
  private waitAt = 0;
  private others = 0;      // cuántos dedos más llegaron a apoyarse en este toque
  private rawMoved = 0;
  private holdT: ReturnType<typeof setTimeout> | undefined;
  private lastTap = { t: 0, clicks: 0 };
  /** Último clic hecho con otro dedo: después de eso lo normal es ponerse a escribir. */
  clickedAt = 0;

  constructor(private pointer: Pointer, swipe3: Swipe3) {
    // trackpad.ts espera un elemento: este solo guarda sus manejadores (la captura del puntero la lleva el teclado).
    const target = {
      addEventListener: (t: string, f: (e: never) => void) => this.on.set(t, f),
      removeEventListener: (t: string) => this.on.delete(t),
      setPointerCapture() {},
    } as unknown as HTMLElement;
    this.stop = trackpad(target, pointer, { swipe3, moveOnly: () => this.moveOnly });
  }

  /** `mover`: este dedo viene de mantener una letra, así que mueve el cursor. */
  down(e: At, mover = false) {
    const f = { x: e.clientX, y: e.clientY, x0: e.clientX, y0: e.clientY };
    if (!this.fingers.size) {
      this.fingers.set(e.pointerId, f);
      this.rawMoved = 0;
      if (mover) this.beginFree(e.pointerId);
      else { this.mode = "raw"; this.fire("pointerdown", e.pointerId, f); }
      return;
    }
    if (this.mode === "raw") {
      // Un dedo que ya venía moviendo el cursor: el que llega es para hacer clic.
      if (this.fingers.size > 1 || this.rawMoved < MOVE_PX || this.pointer.isHeld("left")) {
        this.fingers.set(e.pointerId, f);
        this.fire("pointerdown", e.pointerId, f);
        return;
      }
      const [id, a] = [...this.fingers][0];
      this.fire("pointercancel", id, a);
      this.beginFree(id);
    }
    this.fingers.set(e.pointerId, f);
    if (this.mode === "drag") return;
    if (this.mode === "free") { this.mode = "wait"; this.waitAt = performance.now(); this.others = 0; }
    this.others++;
    for (const g of this.fingers.values()) { g.x0 = g.x; g.y0 = g.y; }
    clearTimeout(this.holdT);
    this.holdT = setTimeout(() => this.grab(e.pointerId), HOLD_MS);
  }

  move(e: PointerEvent) {
    const f = this.fingers.get(e.pointerId);
    if (!f) return;
    const dx = e.clientX - f.x, dy = e.clientY - f.y;
    f.x = e.clientX; f.y = e.clientY;
    if (this.mode === "raw") { this.rawMoved += Math.hypot(dx, dy); this.fire("pointermove", e.pointerId, f); return; }
    if (this.mode === "wait") {
      // Mientras no se sabe, el cursor no se mueve: un clic no debe caer corrido.
      if (gone(f) < MOVE_PX) return;
      const still = [...this.fingers].filter(([, g]) => gone(g) < TOGETHER_PX);
      if (!still.length) { if (this.fingers.size === 2) this.toRaw(); return; }
      this.grab(still[still.length - 1][0]);
      return;
    }
    this.v.x += dx; this.v.y += dy;
    this.fire("pointermove", VIRTUAL, this.v);
  }

  up(e: PointerEvent) {
    const f = this.fingers.get(e.pointerId);
    if (!f) return;
    this.fingers.delete(e.pointerId);
    const ok = e.type === "pointerup";
    if (this.mode === "raw") {
      this.fire(ok ? "pointerup" : "pointercancel", e.pointerId, f);
      if (!this.fingers.size) this.mode = "idle";
      return;
    }
    if (this.mode === "drag" && (e.pointerId === this.anchor || !this.fingers.size)) {
      this.pointer.button("left", false);
      this.clickedAt = performance.now();
      this.mode = "free";
    }
    if (this.mode === "wait") {
      const last = !this.fingers.size;
      // Si el que se levanta es el que movía, el que queda sigue pudiendo ser un clic.
      if (last || (this.fingers.size === 1 && e.pointerId !== this.first)) {
        clearTimeout(this.holdT);
        this.mode = "free";
        if (ok && performance.now() - this.waitAt < TAP_MS + (this.others > 1 ? 100 : 0)) this.click();
      }
    }
    if (this.fingers.size) {
      if (e.pointerId === this.first) this.first = [...this.fingers.keys()][0];
      return;
    }
    this.fire("pointercancel", VIRTUAL, this.v);
    this.mode = "idle";
  }

  close() {
    clearTimeout(this.holdT);
    if (this.mode === "drag") this.pointer.button("left", false);
    this.mode = "idle";
    this.fingers.clear();
    this.stop();
  }

  private click() {
    const now = performance.now();
    this.clickedAt = now;
    if (this.others > 1) { this.pointer.click("right"); this.lastTap = { t: 0, clicks: 0 }; return; }
    const clicks = now - this.lastTap.t < MULTI_TAP_MS ? Math.min(this.lastTap.clicks + 1, 3) : 1;
    this.pointer.click("left", clicks);
    this.lastTap = { t: now, clicks };
  }

  /** Aprieta el botón: `anchor` lo sostiene y se suelta cuando ese dedo se levanta. */
  private grab(anchor: number) {
    clearTimeout(this.holdT);
    if (this.mode !== "wait") return;
    this.mode = "drag";
    this.anchor = anchor;
    this.lastTap = { t: 0, clicks: 0 };
    this.pointer.button("left", true, 1);
  }

  private beginFree(id: number) {
    this.mode = "free";
    this.first = id;
    const f = this.fingers.get(id)!;
    this.v = { x: f.x, y: f.y };
    this.moveOnly = true;
    this.fire("pointerdown", VIRTUAL, this.v);
    this.moveOnly = false;
  }

  /** Dos dedos moviéndose juntos: scroll, con la inercia de trackpad.ts. */
  private toRaw() {
    clearTimeout(this.holdT);
    this.fire("pointercancel", VIRTUAL, this.v);
    this.mode = "raw";
    this.rawMoved = 0;
    for (const [id, f] of this.fingers) this.fire("pointerdown", id, { x: f.x0, y: f.y0 });
    for (const [id, f] of this.fingers) this.fire("pointermove", id, f);
  }

  private fire(t: string, id: number, p: { x: number; y: number }) {
    this.on.get(t)?.({ pointerId: id, clientX: p.x, clientY: p.y, pointerType: "touch", button: 0, preventDefault() {} } as never);
  }
}

/** Cuánto se alejó un dedo desde que se apoyó el último. */
const gone = (f: Finger) => Math.hypot(f.x - f.x0, f.y - f.y0);
