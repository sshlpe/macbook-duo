// P4. Teclado como trackpad: mantener una letra y mover el dedo convierte el teclado en trackpad. Los gestos son los de
// trackpad.ts; aquí solo se le pasan los toques que el teclado (MacKeyboard) decide que no son teclas.
import type { Pointer } from "./pointer";
import { trackpad } from "./trackpad";

type Swipe3 = (dir: "left" | "right" | "up" | "down") => void;

export class KeyPad {
  private on = new Map<string, (e: never) => void>();
  private start: "move" | "drag" | undefined;
  private stop: () => void;

  constructor(pointer: Pointer, swipe3: Swipe3) {
    // trackpad.ts espera un elemento: este solo guarda sus manejadores (la captura del puntero la lleva el teclado).
    const target = {
      addEventListener: (t: string, f: (e: never) => void) => this.on.set(t, f),
      removeEventListener: (t: string) => this.on.delete(t),
      setPointerCapture() {},
    } as unknown as HTMLElement;
    this.stop = trackpad(target, pointer, { swipe3, start: () => this.start });
  }

  /** `start` "move": el dedo que venía apretando la letra; solo mueve (soltarlo no es clic, ni quedarse quieto arrastra).
   *  "drag": sostiene el clic mientras otro dedo mueve. */
  down(e: { pointerId: number; clientX: number; clientY: number }, start?: "move" | "drag") {
    this.start = start;
    // Puede venir de un pointermove (button = -1): se arma como un toque nuevo.
    this.fire("pointerdown", { pointerId: e.pointerId, clientX: e.clientX, clientY: e.clientY, pointerType: "touch", button: 0, preventDefault() {} });
  }
  move(e: PointerEvent) { this.fire("pointermove", e); }
  up(e: PointerEvent) { this.fire(e.type === "pointerup" ? "pointerup" : "pointercancel", e); }
  close() { this.stop(); }

  private fire(t: string, e: object) { this.on.get(t)?.(e as never); }
}
