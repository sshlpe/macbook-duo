// Lógica del teclado compartida por K1 (iOS + fila Mac), K2 (teclado Mac) y K3 (paleta).
//
// Modificadores con tres estados (diseno.md § Detalles del teclado):
//   un toque = sticky (se aplica a la siguiente tecla) · doble toque = bloqueado · mantener = físico
// Con `win` (teclado de Windows) los atajos llevan raw: el host no los traduce. Alt hace atajos y AltGr, símbolos;
// en el Mac ⌥ hace los símbolos.
// Texto: sin ⌘ ni ⌃ viaja como Unicode (independiente del layout del Mac); con ⌘ o ⌃, como tecla física.
import { codeForChar, compose, NON_TEXT, type KeyDef, type Mod } from "./keys";
import type { KeyMods } from "./protocol.gen";
import type { Session } from "./session";
import * as predict from "./predict";

export type ModState = "off" | "sticky" | "locked" | "held";
const MODS: Mod[] = ["meta", "shift", "alt", "ctrl", "fn", "altgr"];
const MOD_CODE: Record<KeyMods, string> = { meta: "MetaLeft", shift: "ShiftLeft", alt: "AltLeft", ctrl: "ControlLeft", fn: "Fn" };
const DOUBLE_TAP_MS = 350;

export class Keyboard {
  mods: Record<Mod, ModState> = { meta: "off", shift: "off", alt: "off", ctrl: "off", fn: "off", altgr: "off" };
  /** Teclado de Windows (setWin). */
  win = false;
  caps = false;
  /** Se está escribiendo una contraseña: la predicción no la ve. */
  secret = false;
  /** Tecla muerta pendiente (´ ` ^ ¨ ~). */
  dead: string | null = null;
  version = 0;
  onChange: () => void = () => {};

  private lastModTap: Partial<Record<Mod, number>> = {};
  private physicalHeld = new Set<KeyMods>();

  constructor(private session: Session) {}

  setWin(on: boolean) {
    if (on === this.win) return;
    this.releaseAll(); // con el modo anterior: lo apretado se suelta con la misma tecla
    this.win = on;
    this.changed();
  }

  /** Los que viajan al host (AltGr no: el símbolo va como texto). */
  active(): KeyMods[] { return MODS.filter((m): m is KeyMods => m !== "altgr" && this.mods[m] !== "off"); }
  /** Un modificador de atajo está activo: la tecla va como tecla física, no como texto. */
  combo() { return this.has("meta") || this.has("ctrl") || (this.win && this.has("alt")); }
  /** Se muestran y escriben los terceros símbolos (⌥ en el Mac, AltGr en Windows). */
  symbols() { return this.has(this.win ? "altgr" : "alt"); }

  private sendKey(code: string, down: boolean, mods: KeyMods[]) {
    this.session.sendInput({ t: "key", code, down, mods, ...(this.win ? { raw: true } : {}) });
  }
  has(m: Mod) { return this.mods[m] !== "off"; }

  // ---------- modificadores ----------

  /** Toque corto en un modificador: off → sticky; doble toque → bloqueado; tocar de nuevo → off. */
  tapMod(m: Mod) {
    const now = performance.now();
    const s = this.mods[m];
    // La tecla Windows sola abre Inicio, como en un PC: no queda puesta. Para ⊞ E se mantiene y se toca E.
    if (this.win && m === "meta") {
      this.shortcut(["MetaLeft"]);
      this.consume();
      return;
    }
    if (s === "off") this.mods[m] = "sticky";
    else if (s === "sticky" && now - (this.lastModTap[m] ?? 0) < DOUBLE_TAP_MS) this.mods[m] = "locked";
    else this.mods[m] = "off";
    this.lastModTap[m] = now;
    this.changed();
  }

  /** Mantener un modificador: se presiona de verdad en el Mac (⌘⇥⇥⇥, ⌘ + clic). */
  holdMod(m: Mod, down: boolean) {
    if (m === "altgr") { this.mods[m] = down ? "held" : "off"; this.changed(); return; }
    if (down) {
      this.mods[m] = "held";
      this.physicalHeld.add(m);
      this.sendKey(MOD_CODE[m], true, []);
    } else if (this.physicalHeld.delete(m)) {
      this.mods[m] = "off";
      this.sendKey(MOD_CODE[m], false, []);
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
    for (const m of this.physicalHeld) this.sendKey(MOD_CODE[m], false, []);
    this.physicalHeld.clear();
    for (const m of MODS) this.mods[m] = "off";
    this.dead = null;
    this.changed();
  }

  // ---------- teclas del teclado Mac (K2) ----------

  /** Tecla presionada (sin modificador propio). Devuelve false si no hizo nada. */
  press(k: KeyDef, down: boolean, repeat = false) {
    const shortcut = this.combo();
    if (NON_TEXT.has(k.code) || shortcut || !k.base) {
      if (k.code === "CapsLock") { if (down && !repeat) { this.caps = !this.caps; this.changed(); } return; }
      if (down) this.cursorKey(k.code, shortcut);
      this.sendKey(k.code, down, this.active());
      if (!down) this.consume();
      return;
    }
    // Teclas de texto: se envía el carácter al soltar la presión (o en cada repetición).
    if (!down && !repeat) return;
    let ch = this.symbols() ? k.alt || k.base : this.has("shift") !== (this.caps && /^[a-zñç]$/.test(k.base)) ? k.shift ?? k.base : k.base;
    if (k.dead && !this.symbols() && !repeat) {
      if (this.dead) { this.text(this.dead + ch); this.dead = null; } else this.dead = ch;
      this.consume();
      this.changed();
      return;
    }
    if (!this.win && this.has("alt") && k.code === "Semicolon") { this.dead = "~"; this.consume(); this.changed(); return; }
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
    if (this.combo()) {
      predict.endWord();
      for (const ch of text) {
        const code = codeForChar(ch);
        if (!code) continue;
        const mods = this.active();
        if (ch !== ch.toLowerCase() && !mods.includes("shift")) mods.push("shift");
        this.sendKey(code, true, mods);
        this.sendKey(code, false, mods);
      }
      this.consume();
      return;
    }
    this.text(text);
    this.consume();
  }

  /** Una tecla física suelta (⌫, ⏎, flechas, esc), con los modificadores activos. */
  tap(code: string) {
    this.cursorKey(code, this.combo());
    const mods = this.active();
    this.sendKey(code, true, mods);
    this.sendKey(code, false, mods);
    this.consume();
  }

  /** Para la predicción: ⌫ borra una letra de la palabra en curso; flechas, ⏎, atajos, etc. la terminan. */
  private cursorKey(code: string, shortcut: boolean) {
    if (code === "Backspace" && !shortcut) predict.backspace();
    else predict.endWord();
  }

  /** `raw`: las teclas ya son de Windows (los gestos del trackpad lo son aunque el teclado sea el de Mac). */
  shortcut(keys: string[], raw = this.win) {
    predict.endWord();
    this.session.sendInput({ t: "shortcut", keys, ...(raw ? { raw: true } : {}) });
  }

  private text(t: string) {
    if (!t) return;
    if (!this.secret) predict.typed(t);
    this.session.sendInput({ t: "text.insert", text: t });
  }

  private changed() {
    this.version++;
    this.onChange();
  }
}
