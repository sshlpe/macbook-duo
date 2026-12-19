// Coordenadas del escenario. En el modo compacto con el teléfono en vertical, la interfaz se dibuja girada
// 90° (iOS no deja bloquear la orientación desde una web app): el escenario mide alto × ancho del
// viewport y lleva un transform. Los eventos llegan en coordenadas del viewport, así que todo lo que
// mide toques o rectángulos pasa por aquí para trabajar en coordenadas locales del escenario.

/** 0 = sin girar. 90 = la interfaz girada en sentido horario: se lee con el teléfono girado a la izquierda
 *  (su parte de arriba hacia la izquierda). -90 = al revés. */
export type Rotation = 0 | 90 | -90;

let rot: Rotation = 0;

export function setRotation(r: Rotation) { rot = r; }
export function rotation(): Rotation { return rot; }

/** Punto del viewport (clientX/clientY) → punto local del escenario. */
export function local(x: number, y: number): { x: number; y: number } {
  if (rot === 90) return { x: y, y: innerWidth - x };
  if (rot === -90) return { x: innerHeight - y, y: x };
  return { x, y };
}

/** Tamaño local del escenario (el viewport, con ancho y alto intercambiados si está girado). */
export function stageSize(): { w: number; h: number } {
  return rot ? { w: innerHeight, h: innerWidth } : { w: innerWidth, h: innerHeight };
}

/** Rectángulo de un elemento en coordenadas locales. Con giros de 90° un rectángulo sigue siendo un
 *  rectángulo alineado a los ejes, así que bastan dos esquinas opuestas. */
export function rectOf(el: Element): { left: number; top: number; width: number; height: number } {
  const r = el.getBoundingClientRect();
  if (!rot) return { left: r.left, top: r.top, width: r.width, height: r.height };
  const a = local(r.left, r.top), b = local(r.right, r.bottom);
  return { left: Math.min(a.x, b.x), top: Math.min(a.y, b.y), width: Math.abs(a.x - b.x), height: Math.abs(a.y - b.y) };
}

/** CSS del escenario girado: mide alto × ancho y se ubica con transform-origin arriba a la izquierda. */
export function stageTransform(r: Rotation, vw: number, vh: number): string | null {
  if (r === 90) return `translate(${vw}px, 0) rotate(90deg)`;
  if (r === -90) return `translate(0, ${vh}px) rotate(-90deg)`;
  return null;
}
