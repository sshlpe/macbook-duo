// Datos del teclado: layout Mac español ISO (K2), teclas especiales y la lista de la paleta de comandos (K3).
import type { KeyMods } from "./protocol.gen";

/** Los del protocolo más "altgr", que es solo del teléfono: elige el tercer símbolo de la tecla (Windows). */
export type Mod = KeyMods | "altgr";

export interface KeyDef {
  code: string;          // KeyboardEvent.code (posición física)
  label?: string;        // texto de la tecla (si no, base)
  base?: string;         // carácter sin modificadores
  shift?: string;
  alt?: string;          // con ⌥ (layout Mac español)
  dead?: boolean;        // tecla muerta (´ ` ^ ¨): se combina con la siguiente vocal
  w?: number;            // ancho relativo (1 = tecla normal)
  mod?: Mod;
  repeat?: boolean;      // se repite al mantener
  small?: boolean;       // etiqueta chica (palabras)
}

const L = (code: string, base: string, shift?: string, alt?: string, extra: Partial<KeyDef> = {}): KeyDef =>
  ({ code, base, shift: shift ?? base.toUpperCase(), alt, ...extra }); // sin repetición al mantener: solo ⌫ y flechas

/** Fila de funciones (más baja, como en el MacBook). */
export const FN_ROW: KeyDef[] = [
  { code: "Escape", label: "esc", small: true, w: 1.5 },
  ...Array.from({ length: 12 }, (_, i) => ({ code: `F${i + 1}`, label: `F${i + 1}`, small: true })),
];

/** Layout Mac "Español - ISO". */
export const ROWS: KeyDef[][] = [
  [
    L("Backquote", "º", "ª", "\\"), L("Digit1", "1", "!", "|"), L("Digit2", "2", "\"", "@"), L("Digit3", "3", "·", "#"),
    L("Digit4", "4", "$", "¢"), L("Digit5", "5", "%", "∞"), L("Digit6", "6", "&", "¬"), L("Digit7", "7", "/", "÷"),
    L("Digit8", "8", "(", "“"), L("Digit9", "9", ")", "”"), L("Digit0", "0", "=", "≠"), L("Minus", "'", "?", "´"),
    L("Equal", "¡", "¿", "‚"), { code: "Backspace", label: "⌫", w: 1.5, repeat: true },
  ],
  [
    { code: "Tab", label: "⇥", w: 1.5 },
    L("KeyQ", "q", "Q", "œ"), L("KeyW", "w", "W", "æ"), L("KeyE", "e", "E", "€"), L("KeyR", "r", "R", "®"),
    L("KeyT", "t", "T", "†"), L("KeyY", "y", "Y", "¥"), L("KeyU", "u", "U"), L("KeyI", "i", "I"),
    L("KeyO", "o", "O", "ø"), L("KeyP", "p", "P", "π"), { ...L("BracketLeft", "`", "^", "["), dead: true },
    L("BracketRight", "+", "*", "]"), { code: "Enter", label: "⏎", w: 1.5 },
  ],
  [
    { code: "CapsLock", label: "⇪", w: 1.8 },
    L("KeyA", "a", "A", "å"), L("KeyS", "s", "S", "∫"), L("KeyD", "d", "D", "∂"), L("KeyF", "f", "F", "ƒ"),
    L("KeyG", "g", "G", ""), L("KeyH", "h", "H", "™"), L("KeyJ", "j", "J", "¶"), L("KeyK", "k", "K", "§"),
    L("KeyL", "l", "L"), L("Semicolon", "ñ", "Ñ", "~"), { ...L("Quote", "´", "¨", "{"), dead: true },
    L("Backslash", "ç", "Ç", "}"), { code: "Enter", label: "", w: 1.2 },
  ],
  [
    { code: "ShiftLeft", label: "⇧", w: 1.3, mod: "shift" },
    L("IntlBackslash", "<", ">", "≤"), L("KeyZ", "z", "Z", "Ω"), L("KeyX", "x", "X", "∑"), L("KeyC", "c", "C", "©"),
    L("KeyV", "v", "V", "√"), L("KeyB", "b", "B", "ß"), L("KeyN", "n", "N"), L("KeyM", "m", "M", "µ"),
    L("Comma", ",", ";", "„"), L("Period", ".", ":", "…"), L("Slash", "-", "_", "–"),
    { code: "ShiftRight", label: "⇧", w: 2.4, mod: "shift" },
  ],
  [
    { code: "Fn", label: "fn", mod: "fn", small: true },
    { code: "ControlLeft", label: "⌃", mod: "ctrl" },
    { code: "AltLeft", label: "⌥", mod: "alt" },
    { code: "MetaLeft", label: "⌘", w: 1.3, mod: "meta" },
    { code: "Space", label: "", base: " ", shift: " ", alt: " ", w: 5.2 },
    { code: "MetaRight", label: "⌘", w: 1.3, mod: "meta" },
    { code: "AltRight", label: "⌥", mod: "alt" },
    { code: "ArrowLeft", label: "←", repeat: true, small: true },
    { code: "ArrowUp", label: "↑", repeat: true, small: true },
    { code: "ArrowDown", label: "↓", repeat: true, small: true },
    { code: "ArrowRight", label: "→", repeat: true, small: true },
  ],
];

/** Símbolos con AltGr del teclado español de Windows (los demás de ⌥ son solo del Mac). */
const ALTGR: Record<string, string> = {
  Backquote: "\\", Digit1: "|", Digit2: "@", Digit3: "#", Digit4: "~", Digit5: "€", Digit6: "¬", KeyE: "€",
  BracketLeft: "[", BracketRight: "]", Quote: "{", Backslash: "}",
};

/** Teclado "Español (España)" de Windows: las mismas teclas de texto; cambian los símbolos y la fila de abajo. */
export const ROWS_WIN: KeyDef[][] = [
  ...ROWS.slice(0, -1).map((row) => row.map((k) => (k.base ? { ...k, alt: ALTGR[k.code] } : k))),
  [
    { code: "ControlLeft", label: "Ctrl", mod: "ctrl", w: 1.3, small: true },
    { code: "MetaLeft", label: "⊞", mod: "meta", w: 1.1 },
    { code: "AltLeft", label: "Alt", mod: "alt", w: 1.1, small: true },
    { code: "Space", label: "", base: " ", shift: " ", alt: " ", w: 5.2 },
    { code: "AltRight", label: "AltGr", mod: "altgr", w: 1.3, small: true },
    { code: "Delete", label: "Supr", w: 1.2, repeat: true, small: true },
    ...ROWS[ROWS.length - 1].slice(-4),
  ],
];

/** Teclas muertas del layout español: la siguiente vocal se compone (´ + e = é). */
const DEAD: Record<string, Record<string, string>> = {
  "´": { a: "á", e: "é", i: "í", o: "ó", u: "ú", A: "Á", E: "É", I: "Í", O: "Ó", U: "Ú" },
  "`": { a: "à", e: "è", i: "ì", o: "ò", u: "ù", A: "À", E: "È", I: "Ì", O: "Ò", U: "Ù" },
  "¨": { a: "ä", e: "ë", i: "ï", o: "ö", u: "ü", A: "Ä", E: "Ë", I: "Ï", O: "Ö", U: "Ü" },
  "^": { a: "â", e: "ê", i: "î", o: "ô", u: "û", A: "Â", E: "Ê", I: "Î", O: "Ô", U: "Û" },
  "~": { n: "ñ", N: "Ñ", a: "ã", o: "õ", A: "Ã", O: "Õ" },
};

export function compose(dead: string, ch: string): string {
  return DEAD[dead]?.[ch] ?? (ch === " " ? dead : dead + ch);
}

/** Para el teclado de iOS con ⌘ o ⌃ activos: el carácter tecleado → la tecla física que lo produce. */
export function codeForChar(ch: string): string | null {
  const c = ch.toLowerCase();
  if (/^[a-z]$/.test(c)) return `Key${c.toUpperCase()}`;
  if (/^[0-9]$/.test(c)) return `Digit${c}`;
  if (c === "ñ") return "Semicolon";
  for (const row of ROWS) for (const k of row) if (k.base === ch || k.shift === ch) return k.code;
  return { " ": "Space" }[c] ?? null;
}

/** Teclas que no producen texto: van siempre como tecla física. */
export const NON_TEXT = new Set([
  "Backspace", "Tab", "Enter", "Escape", "CapsLock", "Delete", "Home", "End", "PageUp", "PageDown",
  "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", ...Array.from({ length: 12 }, (_, i) => `F${i + 1}`),
]);

// ---------- Paleta de comandos (K3) ----------

/** title: qué hace (lo que se muestra); label: versión corta para la fila de favoritos; hint: las teclas,
 *  solo como dato secundario. */
export interface Command { id: string; title: string; label: string; icon?: string; keys: string[]; hint: string; tags?: string }

export const COMMANDS: Command[] = [
  { id: "screenshot", title: "Capturar o grabar la pantalla (menú)", label: "Captura", icon: "camera", keys: ["meta", "shift", "Digit5"], hint: "⌘⇧5", tags: "screenshot grabar video" },
  { id: "screenshot-area", title: "Capturar una zona", label: "Zona", icon: "area", keys: ["meta", "shift", "Digit4"], hint: "⌘⇧4", tags: "screenshot recorte" },
  { id: "screenshot-full", title: "Capturar toda la pantalla", label: "Pantalla", icon: "monitor", keys: ["meta", "shift", "Digit3"], hint: "⌘⇧3", tags: "screenshot" },
  { id: "spotlight", title: "Buscar (Spotlight)", label: "Buscar", icon: "search", keys: ["meta", "Space"], hint: "⌘ Espacio", tags: "buscar abrir app" },
  { id: "app-switch", title: "Volver a la app anterior", label: "Cambiar app", icon: "switch", keys: ["meta", "Tab"], hint: "⌘⇥", tags: "apps alternar" },
  { id: "mission", title: "Ver todas las ventanas (Mission Control)", label: "Ventanas", icon: "grid", keys: ["ctrl", "ArrowUp"], hint: "⌃↑", tags: "ventanas escritorios" },
  { id: "expose", title: "Ventanas de esta app", label: "Ventanas app", icon: "windows", keys: ["ctrl", "ArrowDown"], hint: "⌃↓", tags: "app windows" },
  { id: "desk-left", title: "Escritorio de la izquierda", label: "Escritorio ←", icon: "left", keys: ["ctrl", "ArrowLeft"], hint: "⌃←", tags: "space" },
  { id: "desk-right", title: "Escritorio de la derecha", label: "Escritorio →", icon: "right", keys: ["ctrl", "ArrowRight"], hint: "⌃→", tags: "space" },
  { id: "show-desktop", title: "Mostrar el escritorio", label: "Escritorio", icon: "monitor", keys: ["F11"], hint: "F11", tags: "desktop" },
  { id: "copy", title: "Copiar", label: "Copiar", icon: "copy", keys: ["meta", "KeyC"], hint: "⌘C", tags: "copy" },
  { id: "paste", title: "Pegar", label: "Pegar", icon: "paste", keys: ["meta", "KeyV"], hint: "⌘V", tags: "paste" },
  { id: "cut", title: "Cortar", label: "Cortar", icon: "cut", keys: ["meta", "KeyX"], hint: "⌘X", tags: "cut" },
  { id: "undo", title: "Deshacer", label: "Deshacer", icon: "undo", keys: ["meta", "KeyZ"], hint: "⌘Z", tags: "undo" },
  { id: "redo", title: "Rehacer", label: "Rehacer", icon: "redo", keys: ["meta", "shift", "KeyZ"], hint: "⌘⇧Z", tags: "redo" },
  { id: "select-all", title: "Seleccionar todo", label: "Todo", icon: "all", keys: ["meta", "KeyA"], hint: "⌘A", tags: "all" },
  { id: "find", title: "Buscar en la página o documento", label: "Buscar aquí", icon: "search", keys: ["meta", "KeyF"], hint: "⌘F", tags: "find" },
  { id: "save", title: "Guardar", label: "Guardar", icon: "save", keys: ["meta", "KeyS"], hint: "⌘S", tags: "save" },
  { id: "new-tab", title: "Pestaña nueva", label: "Pestaña", icon: "plus", keys: ["meta", "KeyT"], hint: "⌘T", tags: "tab" },
  { id: "close", title: "Cerrar ventana o pestaña", label: "Cerrar", icon: "close", keys: ["meta", "KeyW"], hint: "⌘W", tags: "close" },
  { id: "reopen-tab", title: "Reabrir la pestaña cerrada", label: "Reabrir", icon: "reopen", keys: ["meta", "shift", "KeyT"], hint: "⌘⇧T", tags: "tab" },
  { id: "quit", title: "Salir de la app", label: "Salir", icon: "power", keys: ["meta", "KeyQ"], hint: "⌘Q", tags: "quit cerrar" },
  { id: "hide", title: "Ocultar la app", label: "Ocultar", icon: "eye", keys: ["meta", "KeyH"], hint: "⌘H", tags: "hide" },
  { id: "minimize", title: "Minimizar la ventana", label: "Minimizar", icon: "minus", keys: ["meta", "KeyM"], hint: "⌘M", tags: "minimize" },
  { id: "fullscreen", title: "Pantalla completa (app)", label: "Completa", icon: "expand", keys: ["ctrl", "meta", "KeyF"], hint: "⌃⌘F", tags: "fullscreen" },
  { id: "prefs", title: "Ajustes de la app", label: "Ajustes", icon: "gear", keys: ["meta", "Comma"], hint: "⌘,", tags: "preferencias" },
  { id: "emoji", title: "Emojis y símbolos", label: "Emojis", icon: "smile", keys: ["ctrl", "meta", "Space"], hint: "⌃⌘ Espacio", tags: "emoji" },
  { id: "force-quit", title: "Forzar la salida de una app", label: "Forzar salida", icon: "alert", keys: ["alt", "meta", "Escape"], hint: "⌥⌘Esc", tags: "colgada" },
  { id: "lock", title: "Bloquear la pantalla", label: "Bloquear", icon: "lock", keys: ["ctrl", "meta", "KeyQ"], hint: "⌃⌘Q", tags: "lock" },
  { id: "finder-new", title: "Ventana nueva", label: "Ventana", icon: "window", keys: ["meta", "KeyN"], hint: "⌘N", tags: "new" },
  { id: "refresh", title: "Recargar la página", label: "Recargar", icon: "refresh", keys: ["meta", "KeyR"], hint: "⌘R", tags: "reload" },
  { id: "back", title: "Atrás", label: "Atrás", icon: "left", keys: ["meta", "BracketLeft"], hint: "⌘[", tags: "back" },
  { id: "forward", title: "Adelante", label: "Adelante", icon: "right", keys: ["meta", "BracketRight"], hint: "⌘]", tags: "forward" },
];

/** Lo mismo para el teclado de Windows: las teclas van tal cual (raw), sin pasar por la traducción del host. */
export const COMMANDS_WIN: Command[] = [
  { id: "start", title: "Menú Inicio", label: "Inicio", icon: "grid", keys: ["MetaLeft"], hint: "⊞", tags: "start buscar abrir app" },
  { id: "spotlight", title: "Buscar en Windows", label: "Buscar", icon: "search", keys: ["meta", "KeyS"], hint: "⊞ S", tags: "buscar abrir app" },
  { id: "screenshot", title: "Capturar una zona (Recortes)", label: "Captura", icon: "camera", keys: ["meta", "shift", "KeyS"], hint: "⊞ Mayús S", tags: "screenshot recorte" },
  { id: "screenshot-full", title: "Capturar toda la pantalla (Imágenes)", label: "Pantalla", icon: "monitor", keys: ["meta", "PrintScreen"], hint: "⊞ ImprPant", tags: "screenshot" },
  { id: "app-switch", title: "Volver a la app anterior", label: "Cambiar app", icon: "switch", keys: ["alt", "Tab"], hint: "Alt Tab", tags: "apps alternar" },
  { id: "mission", title: "Vista de tareas", label: "Ventanas", icon: "windows", keys: ["meta", "Tab"], hint: "⊞ Tab", tags: "ventanas escritorios" },
  { id: "show-desktop", title: "Mostrar el escritorio", label: "Escritorio", icon: "monitor", keys: ["meta", "KeyD"], hint: "⊞ D", tags: "desktop" },
  { id: "desk-left", title: "Escritorio de la izquierda", label: "Escritorio ←", icon: "left", keys: ["ctrl", "meta", "ArrowLeft"], hint: "Ctrl ⊞ ←", tags: "virtual" },
  { id: "desk-right", title: "Escritorio de la derecha", label: "Escritorio →", icon: "right", keys: ["ctrl", "meta", "ArrowRight"], hint: "Ctrl ⊞ →", tags: "virtual" },
  { id: "explorer", title: "Explorador de archivos", label: "Archivos", icon: "window", keys: ["meta", "KeyE"], hint: "⊞ E", tags: "carpetas explorer" },
  { id: "copy", title: "Copiar", label: "Copiar", icon: "copy", keys: ["ctrl", "KeyC"], hint: "Ctrl C", tags: "copy" },
  { id: "paste", title: "Pegar", label: "Pegar", icon: "paste", keys: ["ctrl", "KeyV"], hint: "Ctrl V", tags: "paste" },
  { id: "clipboard", title: "Historial del portapapeles", label: "Historial", icon: "paste", keys: ["meta", "KeyV"], hint: "⊞ V", tags: "copiar pegar" },
  { id: "cut", title: "Cortar", label: "Cortar", icon: "cut", keys: ["ctrl", "KeyX"], hint: "Ctrl X", tags: "cut" },
  { id: "undo", title: "Deshacer", label: "Deshacer", icon: "undo", keys: ["ctrl", "KeyZ"], hint: "Ctrl Z", tags: "undo" },
  { id: "redo", title: "Rehacer", label: "Rehacer", icon: "redo", keys: ["ctrl", "KeyY"], hint: "Ctrl Y", tags: "redo" },
  { id: "select-all", title: "Seleccionar todo", label: "Todo", icon: "all", keys: ["ctrl", "KeyA"], hint: "Ctrl A", tags: "all" },
  { id: "find", title: "Buscar en la página o documento", label: "Buscar aquí", icon: "search", keys: ["ctrl", "KeyF"], hint: "Ctrl F", tags: "find" },
  { id: "save", title: "Guardar", label: "Guardar", icon: "save", keys: ["ctrl", "KeyS"], hint: "Ctrl S", tags: "save" },
  { id: "new-tab", title: "Pestaña nueva", label: "Pestaña", icon: "plus", keys: ["ctrl", "KeyT"], hint: "Ctrl T", tags: "tab" },
  { id: "close", title: "Cerrar la pestaña", label: "Cerrar", icon: "close", keys: ["ctrl", "KeyW"], hint: "Ctrl W", tags: "close" },
  { id: "reopen-tab", title: "Reabrir la pestaña cerrada", label: "Reabrir", icon: "reopen", keys: ["ctrl", "shift", "KeyT"], hint: "Ctrl Mayús T", tags: "tab" },
  { id: "finder-new", title: "Ventana nueva", label: "Ventana", icon: "window", keys: ["ctrl", "KeyN"], hint: "Ctrl N", tags: "new" },
  { id: "quit", title: "Cerrar la app", label: "Salir", icon: "power", keys: ["alt", "F4"], hint: "Alt F4", tags: "quit cerrar" },
  { id: "minimize", title: "Minimizar la ventana", label: "Minimizar", icon: "minus", keys: ["meta", "ArrowDown"], hint: "⊞ ↓", tags: "minimize" },
  { id: "maximize", title: "Maximizar la ventana", label: "Maximizar", icon: "expand", keys: ["meta", "ArrowUp"], hint: "⊞ ↑", tags: "maximize" },
  { id: "snap-left", title: "Ventana a la mitad izquierda", label: "Mitad ←", icon: "left", keys: ["meta", "ArrowLeft"], hint: "⊞ ←", tags: "acoplar" },
  { id: "snap-right", title: "Ventana a la mitad derecha", label: "Mitad →", icon: "right", keys: ["meta", "ArrowRight"], hint: "⊞ →", tags: "acoplar" },
  { id: "fullscreen", title: "Pantalla completa (app)", label: "Completa", icon: "expand", keys: ["F11"], hint: "F11", tags: "fullscreen" },
  { id: "refresh", title: "Recargar la página", label: "Recargar", icon: "refresh", keys: ["F5"], hint: "F5", tags: "reload" },
  { id: "rename", title: "Cambiar nombre (archivos)", label: "Renombrar", icon: "window", keys: ["F2"], hint: "F2", tags: "rename" },
  { id: "back", title: "Atrás", label: "Atrás", icon: "left", keys: ["alt", "ArrowLeft"], hint: "Alt ←", tags: "back" },
  { id: "forward", title: "Adelante", label: "Adelante", icon: "right", keys: ["alt", "ArrowRight"], hint: "Alt →", tags: "forward" },
  { id: "home", title: "Inicio de la línea", label: "Inicio línea", icon: "left", keys: ["Home"], hint: "Inicio", tags: "home" },
  { id: "end", title: "Fin de la línea", label: "Fin línea", icon: "right", keys: ["End"], hint: "Fin", tags: "end" },
  { id: "emoji", title: "Emojis y símbolos", label: "Emojis", icon: "smile", keys: ["meta", "Period"], hint: "⊞ .", tags: "emoji" },
  { id: "prefs", title: "Configuración de Windows", label: "Configuración", icon: "gear", keys: ["meta", "KeyI"], hint: "⊞ I", tags: "ajustes" },
  { id: "force-quit", title: "Administrador de tareas", label: "Tareas", icon: "alert", keys: ["ctrl", "shift", "Escape"], hint: "Ctrl Mayús Esc", tags: "colgada forzar" },
  { id: "lock", title: "Bloquear la pantalla", label: "Bloquear", icon: "lock", keys: ["meta", "KeyL"], hint: "⊞ L", tags: "lock" },
  { id: "sas", title: "Ctrl+Alt+Supr (en modo VPS)", label: "Ctrl Alt Supr", icon: "lock", keys: ["ctrl", "alt", "Delete"], hint: "Ctrl Alt Supr", tags: "contraseña iniciar sesión desbloquear cad" },
];

/** Favoritos de la fila Mac (diseno.md § Detalles del teclado). */
export const FAVORITES = ["screenshot", "copy", "paste", "undo", "spotlight"];

/** Gestos de 3 dedos → atajo equivalente (nivel N2 de gestos-y-comandos.md). */
export const SWIPE3: Record<"left" | "right" | "up" | "down", string[]> = {
  left: ["ctrl", "ArrowRight"],  // el contenido va a la izquierda: escritorio de la derecha
  right: ["ctrl", "ArrowLeft"],
  up: ["ctrl", "ArrowUp"],       // Mission Control
  down: ["ctrl", "ArrowDown"],   // Exposé
};

/** Los mismos gestos en Windows, como en un trackpad de precisión. */
export const SWIPE3_WIN: typeof SWIPE3 = {
  left: ["ctrl", "meta", "ArrowRight"],
  right: ["ctrl", "meta", "ArrowLeft"],
  up: ["meta", "Tab"],      // Vista de tareas
  down: ["meta", "KeyD"],   // mostrar el escritorio
};
