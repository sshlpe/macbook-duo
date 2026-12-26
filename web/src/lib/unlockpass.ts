// La contraseña de cada computador, para que se desbloquee solo al entrar. Queda en este teléfono, cifrada, junto
// al emparejamiento (olvidar el computador la borra). La clave sale de la misma huella o Face ID con que se entra
// (lock.ts, extensión PRF de la llave de acceso): sin ese gesto no se puede leer. Donde el navegador no la tiene, se
// usa una clave no extraíble guardada aparte, la misma protección que la clave del dispositivo.
import { passKey } from "./lock";
import { savePairing, type Pairing } from "./pairing";
import type { InputMessage } from "./protocol.gen";

export interface SavedPass { iv: Uint8Array<ArrayBuffer>; data: ArrayBuffer; /** Solo sin PRF. */ key?: CryptoKey }

export async function rememberPassword(p: Pairing, password: string) {
  const bound = passKey();
  const key = bound ?? (await crypto.subtle.generateKey({ name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]));
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const data = await crypto.subtle.encrypt({ name: "AES-GCM", iv }, key, new TextEncoder().encode(password));
  p.pass = { iv, data, ...(bound ? {} : { key }) };
  await savePairing(p);
}

/** null: no hay, o esta vez no se puede leer. */
export async function recallPassword(p: Pairing): Promise<string | null> {
  const key = p.pass?.key ?? passKey();
  if (!p.pass || !key) return null;
  try { return new TextDecoder().decode(await crypto.subtle.decrypt({ name: "AES-GCM", iv: p.pass.iv }, key, p.pass.data)); }
  catch { return null; }
}

export async function dropPassword(p: Pairing) {
  delete p.pass;
  await savePairing(p);
}

const MODIFIER = /^(Shift|Meta|Alt|Control)(Left|Right)$|^(CapsLock|Fn)$/;
const WINDOW_MS = 8000;

/** Sigue lo que se escribe en la pantalla de contraseña, para ofrecer guardarla si resultó ser la correcta. Solo en
 *  memoria y solo mientras el computador dice que está bloqueado. Ante la duda no propone nada. */
export class TypedPassword {
  private buf = "";
  private unsure = false;
  private entered: { text: string; at: number } | null = null;
  private lastText = -Infinity;

  /** Acaba de saberse que está bloqueado: lo escrito justo antes pudo caer en el campo sin que lo viéramos. */
  begin() { this.reset(); this.entered = null; this.unsure = performance.now() - this.lastText < 10000; }
  private reset() { this.buf = ""; this.unsure = false; }

  feed(m: InputMessage, locked: boolean) {
    if (m.t === "text.insert") this.lastText = performance.now();
    if (!locked) return;
    if (m.t === "text.insert") {
      this.buf += m.text;
      if (m.then === "enter") this.enter();
    } else if (m.t === "shortcut") {
      if (m.keys.join("+") === "ctrl+alt+Delete") this.reset(); else this.unsure = true;
    } else if (m.t === "key" && m.down && !MODIFIER.test(m.code)) {
      if (m.code === "Enter" || m.code === "NumpadEnter") this.enter();
      else if (m.code === "Backspace" && !m.mods.some((x) => x !== "shift")) this.buf = [...this.buf].slice(0, -1).join("");
      else if (m.code === "Escape") this.reset();
      else this.unsure = true;
    }
  }
  private enter() {
    this.entered = this.buf && !this.unsure ? { text: this.buf, at: performance.now() } : null;
    this.reset();
  }

  /** Se desbloqueó: la contraseña que lo hizo, si se escribió recién. */
  take(): string | null {
    const e = this.entered;
    this.entered = null;
    this.reset();
    return e && performance.now() - e.at < WINDOW_MS ? e.text : null;
  }
}
