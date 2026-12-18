<script lang="ts">
  // K1: el teclado de iOS + la fila Mac encima. Un textarea invisible recibe lo que escribe iOS; cada cambio
  // se traduce en borrar/insertar en el Mac. Así funcionan el autocorrector, el dictado y el swipe: si iOS
  // corrige una palabra, se borra y se reescribe en el Mac igual que en el teléfono.
  import { FAVORITES, COMMANDS, type Mod } from "../lib/keys";
  import type { Keyboard } from "../lib/keyboard";

  let { kb, version, onPalette, onSwitch, onHide, onBlur = () => {}, showTextarea = true, pointerMode, onPointer, padOn = false, onPad }:
    { kb: Keyboard; version: number; onPalette: () => void; onSwitch: () => void; onHide: () => void; onBlur?: () => void;
      showTextarea?: boolean; pointerMode?: "touch" | "trackpad"; onPointer?: () => void;
      padOn?: boolean; onPad?: () => void } = $props();

  /** Los atajos favoritos se muestran a pedido (botón ★), para no quitarle alto a la pantalla. */
  let showFavs = $state(localStorage.getItem("k1favs") === "1");
  $effect(() => localStorage.setItem("k1favs", showFavs ? "1" : "0"));

  const S = "\u200B"; // centinela: permite detectar ⌫ con el campo "vacío"
  let ta = $state<HTMLTextAreaElement>();
  let prev = S;
  let enterSent = false;
  let compose = $state(localStorage.getItem("k1compose") !== "0"); // Composición (autocorrector) o Directo
  $effect(() => localStorage.setItem("k1compose", compose ? "1" : "0"));

  /** Abre el teclado de iOS. Tiene que llamarse dentro de un toque del usuario. */
  export function open() { ta?.focus({ preventScroll: true }); }
  export function close() { ta?.blur(); }
  /** El cursor del Mac se movió (clic en otra parte): el contexto del autocorrector ya no vale. */
  export function reset() { if (ta) { ta.value = S; prev = S; } }

  function onInput() {
    if (!ta) return;
    const val = ta.value;
    const gone = !val.startsWith(S);              // se borró el centinela: un ⌫ con el campo vacío
    const p = prev.slice(1), v = gone ? val : val.slice(1);
    let k = 0;
    while (k < p.length && k < v.length && p[k] === v[k]) k++;
    const del = p.length - k + (gone ? 1 : 0);
    let ins = v.slice(k);
    for (let i = 0; i < del; i++) kb.tap("Backspace");
    // Un salto de línea es la tecla Return (una sola vez, aunque iOS no haya dejado cancelar el beforeinput).
    const nl = ins.indexOf("\n");
    if (nl >= 0) {
      if (nl > 0) kb.typed(ins.slice(0, nl));
      if (!enterSent) kb.tap("Enter");
      enterSent = false;
      ta.value = S; prev = S;
      return;
    }
    if (ins) kb.typed(ins);
    // Mantener el buffer corto (y siempre con el centinela al inicio).
    let next = S + v;
    if (next.length > 240 && /\s$/.test(v)) next = S;
    if (next !== val) ta.value = next;
    prev = next;
    ta.setSelectionRange(next.length, next.length);
  }

  function onBeforeInput(e: InputEvent) {
    if (e.inputType === "insertLineBreak" || e.inputType === "insertParagraph") {
      e.preventDefault();
      kb.tap("Enter");
      enterSent = true;
      reset();
      setTimeout(() => (enterSent = false), 300);
    }
  }

  // El caret siempre al final: si iOS lo mueve (trackpad de la barra espaciadora), el diff dejaría de cuadrar.
  function keepCaretAtEnd() { if (ta && document.activeElement === ta) ta.setSelectionRange(ta.value.length, ta.value.length); }

  // ---- botones de la fila (no deben quitarle el foco al textarea) ----
  const HOLD_MS = 320;
  let holdTimer: ReturnType<typeof setTimeout> | null = null;
  let heldMod: Mod | null = null;
  function modDown(e: PointerEvent, m: Mod) {
    e.preventDefault();
    heldMod = null;
    holdTimer = setTimeout(() => { heldMod = m; kb.holdMod(m, true); }, HOLD_MS);
  }
  /** iOS cancela el toque si la fila se desplaza: nunca debe quedar un modificador presionado. */
  function modCancel(m: Mod) {
    if (holdTimer) clearTimeout(holdTimer);
    holdTimer = null;
    if (heldMod === m) kb.holdMod(m, false);
    heldMod = null;
  }
  function modUp(e: PointerEvent, m: Mod) {
    e.preventDefault();
    if (holdTimer) clearTimeout(holdTimer);
    if (heldMod === m) kb.holdMod(m, false); else kb.tapMod(m);
    heldMod = null;
  }
  const act = (f: () => void) => (e: PointerEvent) => { e.preventDefault(); f(); };
  const noFocus = (e: Event) => e.preventDefault();
  const favs = FAVORITES.map((id) => COMMANDS.find((c) => c.id === id)!).filter(Boolean);
  const st = (m: Mod) => { void version; return kb.mods[m]; };
</script>

<div class="row" role="toolbar" tabindex="-1" onmousedown={noFocus} ontouchstart={noFocus}>
  <button class="k" onpointerup={act(() => kb.tap("Escape"))}>esc</button>
  <button class="k" onpointerup={act(() => kb.tap("Tab"))}>⇥</button>
  {#each [["ctrl", "⌃"], ["alt", "⌥"], ["meta", "⌘"], ["shift", "⇧"]] as [m, l] (m)}
    <button class="k mod {st(m as Mod)}" onpointerdown={(e) => modDown(e, m as Mod)} onpointerup={(e) => modUp(e, m as Mod)}
      onpointercancel={() => modCancel(m as Mod)}>{l}</button>
  {/each}
  <span class="sep"></span>
  <button class="k" onpointerup={act(() => kb.tap("ArrowLeft"))}>←</button>
  <button class="k" onpointerup={act(() => kb.tap("ArrowUp"))}>↑</button>
  <button class="k" onpointerup={act(() => kb.tap("ArrowDown"))}>↓</button>
  <button class="k" onpointerup={act(() => kb.tap("ArrowRight"))}>→</button>
  <span class="grow"></span>
  {#if pointerMode && onPointer}
    <button class="k" class:on={pointerMode === "trackpad"} onpointerup={act(onPointer)}
      title="Tocar la pantalla: táctil o trackpad">{pointerMode === "trackpad" ? "↖︎" : "☝︎"}</button>
  {/if}
  {#if onPad}<button class="k" class:on={padOn} onpointerup={act(onPad)} title="Trackpad">▭</button>{/if}
  <button class="k" class:on={showFavs} onpointerup={act(() => (showFavs = !showFavs))} title="Atajos favoritos">★</button>
  <button class="k" class:on={compose} onpointerup={act(() => (compose = !compose))} title="Autocorrector">{compose ? "Aa✓" : "Aa"}</button>
  <button class="k" onpointerup={act(onPalette)} title="Comandos">⌘…</button>
  <button class="k" onpointerup={act(onSwitch)} title="Teclado Mac">⌨︎</button>
  <button class="k" onpointerup={act(onHide)} title="Ocultar teclado">⌄</button>
</div>
{#if showFavs}
  <div class="row favs" role="toolbar" tabindex="-1" onmousedown={noFocus} ontouchstart={noFocus}>
    {#each favs as c (c.id)}<button class="k fav" onpointerup={act(() => kb.shortcut(c.keys))} title={c.title}>{c.hint}</button>{/each}
  </div>
{/if}

{#if showTextarea}
  <!-- Fuera de la vista pero enfocable; 16 px para que iOS no haga zoom al enfocar. -->
  <textarea bind:this={ta} class="sink" value={S} rows="1"
    autocomplete="off" autocapitalize={compose ? "sentences" : "off"} autocorrect={compose ? "on" : "off"} spellcheck={compose}
    oninput={onInput} onbeforeinput={onBeforeInput} onblur={onBlur} onselect={keepCaretAtEnd} onclick={keepCaretAtEnd} onkeyup={keepCaretAtEnd}></textarea>
{/if}

<style>
  .row {
    display: flex; align-items: center; gap: 5px; padding: 5px 6px; overflow-x: auto; scrollbar-width: none;
    background: #1c1c1e; border-top: 1px solid #2c2c2e; -webkit-user-select: none; user-select: none;
  }
  .row::-webkit-scrollbar { display: none; }
  .k {
    flex: 0 0 auto; min-width: 34px; height: 30px; padding: 0 7px; border-radius: 7px; font-size: 15px; font-weight: 500;
    background: #3a3a3c; color: #f2f2f7;
  }
  .k.mod { min-width: 38px; font-size: 17px; }
  .k.sticky, .k.on { background: #0a84ff; color: #fff; }
  .k.locked { background: #0a84ff; color: #fff; box-shadow: inset 0 0 0 2px #fff; }
  .k.held { background: #0060df; }
  .k.fav { font-size: 13px; background: #2c2c2e; }
  .row.favs { border-top: 0; padding-top: 0; }
  .sep { width: 1px; height: 22px; background: #3a3a3c; flex: 0 0 auto; }
  .grow { flex: 1 0 4px; }
  .sink {
    position: fixed; left: 0; bottom: 0; width: 1px; height: 1px; opacity: 0; font-size: 16px;
    border: 0; padding: 0; resize: none; caret-color: transparent; color: transparent; background: transparent;
  }
</style>
