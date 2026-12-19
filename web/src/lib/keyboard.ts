// Lógica del teclado compartida por K1 (iOS + fila Mac), K2 (teclado Mac) y K3 (paleta).
//
// Modificadores con tres estados (diseno.md § Detalles del teclado):
//   un toque = sticky (se aplica a la siguiente tecla) · doble toque = bloqueado · mantener = físico
// Texto: sin ⌘ ni ⌃ viaja como Unicode (independiente del layout del Mac); con ⌘ o ⌃, como tecla física.
import { codeForChar, compose, NON_TEXT, type KeyDef, type Mod } from "./keys";
import type { Session } from "./session";
import * as predict from "./predict";

export type ModState = "off" | "sticky" | "locked" | "held";
const MODS: Mod[] = ["meta", "shift", "alt", "ctrl", "fn"];
const MOD_CODE: Record<Mod, string> = { meta: "MetaLeft", shift: "ShiftLeft", alt: "AltLeft", ctrl: "ControlLeft", fn: "Fn" };
const DOUBLE_TAP_MS = 350;

export class Keyboard {
  mods: Record<Mod, ModState> = { meta: "off", shift: "off", alt: "off", ctrl: "off", fn: "off" };
  caps = false;
  /** Tecla muerta pendiente (´ ` ^ ¨ ~). */
  dead: string | null = null;
  version = 0;
  onChange: () => void = () => {};

  private lastModTap: Partial<Record<Mod, number>> = {};
  private physicalHeld = new Set<Mod>();

  constructor(private session: Session) {}

  active(): Mod[] { return MODS.filter((m) => this.mods[m] !== "off"); }
  has(m: Mod) { return this.mods[m] !== "off"; }

  // ---------- modificadores ----------

  /** Toque corto en un modificador: off → sticky; doble toque → bloqueado; tocar de nuevo → off. */
  tapMod(m: Mod) {
    const now = performance.now();
    const s = this.mods[m];
    if (s === "off") this.mods[m] = "sticky";
    else if (s === "sticky" && now - (this.lastModTap[m] ?? 0) < DOUBLE_TAP_MS) this.mods[m] = "locked";
    else this.mods[m] = "off";
    this.lastModTap[m] = now;
    this.changed();
  }

  /** Mantener un modificador: se presiona de verdad en el Mac (⌘⇥⇥⇥, ⌘ + clic). */
  holdMod(m: Mod, down: boolean) {
    if (down) {
      this.mods[m] = "held";
      this.physicalHeld.add(m);
      this.session.sendInput({ t: "key", code: MOD_CODE[m], down: true, mods: [] });
    } else if (this.physicalHeld.delete(m)) {
      this.mods[m] = "off";
      this.session.sendInput({ t: "key", code: MOD_CODE[m], down: false, mods: [] });
    }
    this.changed();
  }

  /** Después de una tecla, los sticky se sueltan (los bloqueados y mantenidos siguen). */
  private consume() {
    let any = false;
    for (const m of MODS) if (this.mods[m] === "sticky") { this.mods[m] = "off"; any = true; }
    if (any) this.changed();
  }

  releaseAll() {
    for (const m of this.physicalHeld) this.session.sendInput({ t: "key", code: MOD_CODE[m], down: false, mods: [] });
    this.physicalHeld.clear();
    for (const m of MODS) this.mods[m] = "off";
    this.dead = null;
    this.changed();
  }

  // ---------- teclas del teclado Mac (K2) ----------

  /** Tecla presionada (sin modificador propio). Devuelve false si no hizo nada. */
  press(k: KeyDef, down: boolean, repeat = false) {
    const shortcut = this.has("meta") || this.has("ctrl");
    if (NON_TEXT.has(k.code) || shortcut || !k.base) {
      if (k.code === "CapsLock") { if (down && !repeat) { this.caps = !this.caps; this.changed(); } return; }
      if (down) this.cursorKey(k.code, shortcut);
      this.session.sendInput({ t: "key", code: k.code, down, mods: this.active() });
      if (!down) this.consume();
      return;
    }
    // Teclas de texto: se envía el carácter al soltar la presión (o en cada repetición).
    if (!down && !repeat) return;
    let ch = this.has("alt") ? k.alt || k.base : this.has("shift") !== (this.caps && /^[a-zñç]$/.test(k.base)) ? k.shift ?? k.base : k.base;
    if (k.dead && !this.has("alt") && !repeat) {
      if (this.dead) { this.text(this.dead + ch); this.dead = null; } else this.dead = ch;
      this.consume();
      this.changed();
      return;
    }
    if (this.has("alt") && k.code === "Semicolon") { this.dead = "~"; this.consume(); this.changed(); return; }
    if (this.dead) { ch = compose(this.dead, ch); this.dead = null; this.changed(); }
    this.text(ch);
    this.consume();
  }

  /** Deslizar hacia abajo sobre una tecla: el símbolo de arriba sin tocar ⇧ (2 → ", a → A). */
  flick(k: KeyDef) {
    const ch = this.has("shift") ? k.base : k.shift;
    if (!ch) return;
    if (this.dead) { this.text(compose(this.dead, ch)); this.dead = null; this.changed(); } else this.text(ch);
    this.consume();
  }

  /** Carácter elegido en el menú de mantener (2 → " o @): se escribe tal cual, sin pasar por ⌥ ni ⇧. */
  choose(ch: string) {
    if (this.dead) { this.text(compose(this.dead, ch)); this.dead = null; this.changed(); } else this.text(ch);
    this.consume();
  }

  // ---------- texto del teclado de iOS (K1) ----------

  /** Texto escrito con el teclado de iOS. Con ⌘ o ⌃ activos, cada carácter es un atajo (⌘C). */
  typed(text: string) {
    if (this.has("meta") || this.has("ctrl")) {
      predict.endWord();
      for (const ch of text) {
        const code = codeForChar(ch);
        if (!code) continue;
        const mods = this.active();
        if (ch !== ch.toLowerCase() && !mods.includes("shift")) mods.push("shift");
        this.session.sendInput({ t: "key", code, down: true, mods });
        this.session.sendInput({ t: "key", code, down: false, mods });
      }
      this.consume();
      return;
    }
    this.text(text);
    this.consume();
  }

  /** Una tecla física suelta (⌫, ⏎, flechas, esc), con los modificadores activos. */
  tap(code: string) {
    this.cursorKey(code, this.has("meta") || this.has("ctrl"));
    const mods = this.active();
    this.session.sendInput({ t: "key", code, down: true, mods });
    this.session.sendInput({ t: "key", code, down: false, mods });
    this.consume();
  }

  /** Para la predicción: ⌫ borra una letra de la palabra en curso; flechas, ⏎, atajos, etc. la terminan. */
  private cursorKey(code: string, shortcut: boolean) {
    if (code === "Backspace" && !shortcut) predict.backspace();
    else predict.endWord();
  }

  shortcut(keys: string[]) {
    predict.endWord();
    this.session.sendInput({ t: "shortcut", keys });
  }

  private text(t: string) {
    if (!t) return;
    predict.typed(t);
    this.session.sendInput({ t: "text.insert", text: t });
  }

  private changed() {
    this.version++;
    this.onChange();
  }
}
