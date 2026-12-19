// Modos del Duo (diseno.md § Modos) a partir de la postura, con la regla validada en el teléfono:
//   folded + 2 segmentos verticales (apilados)   → laptop
//   folded + 2 segmentos horizontales (lado a lado) → libro
//   continuous + lado corto ≥ 600                → tablet (pantalla interior abierta)
//   continuous + lado corto < 600                → compacto (pantalla exterior, 461 px)
// Durante la animación de plegado Safari informa valores intermedios: se lee ~300 ms después del último
// cambio (eso lo hace quien escucha `onModeChange`).

export type Mode = "laptop" | "libro" | "tablet" | "compacto";

type Posture = { type: string; addEventListener(t: "change", f: () => void): void; removeEventListener(t: "change", f: () => void): void };
const posture = (navigator as Navigator & { devicePosture?: Posture }).devicePosture;

/** Hay APIs de plegado (Safari con los feature flags). Sin ellas el modo se elige por tamaño y a mano. */
export const hasPosture = !!posture;

export function detectMode(): Mode {
  const short = Math.min(innerWidth, innerHeight);
  if (posture?.type === "folded") {
    if (matchMedia("(vertical-viewport-segments: 2)").matches) return "laptop";
    if (matchMedia("(horizontal-viewport-segments: 2)").matches) return "libro";
    return innerWidth > innerHeight ? "libro" : "laptop";
  }
  return short >= 600 ? "tablet" : "compacto";
}

/** Avisa con el modo ya estable (300 ms después del último cambio de postura o de tamaño). */
export function onModeChange(f: (m: Mode) => void): () => void {
  let t: ReturnType<typeof setTimeout>;
  const fire = () => { clearTimeout(t); t = setTimeout(() => f(detectMode()), 300); };
  posture?.addEventListener("change", fire);
  addEventListener("resize", fire);
  return () => { clearTimeout(t); posture?.removeEventListener("change", fire); removeEventListener("resize", fire); };
}

/** La pantalla del Mac va arriba/izquierda y los controles abajo/derecha (vista dividida). */
export const isSplit = (m: Mode) => m === "laptop" || m === "libro";

/** Posición del pliegue en px CSS (y en laptop, x en libro), del inicio del segundo segmento. Es la medida
 *  confiable de los segmentos (diseno.md); no depende de innerHeight, que iOS a veces deja achicado.
 *  null si no hay segmentos o el valor no cuadra (fuera del 35–65 % del viewport). */
export function foldPosition(m: Mode): number | null {
  const segs = (window as Window & { viewport?: { segments?: DOMRect[] } }).viewport?.segments;
  if (!segs || segs.length < 2 || (m !== "laptop" && m !== "libro")) return null;
  const v = m === "laptop" ? segs[1].y : segs[1].x;
  const span = m === "laptop" ? Math.max(innerHeight, visualViewport?.height ?? 0) : innerWidth;
  return v > span * 0.35 && v < span * 0.65 ? v : null;
}
