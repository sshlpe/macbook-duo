<script lang="ts">
  // K2: teclado Mac español ISO dibujado en la web. Multitáctil: se puede mantener ⌘ con un dedo y tocar ⇥ con otro.
  import { onDestroy } from "svelte";
  import { FN_ROW, ROWS, type KeyDef } from "../lib/keys";
  import type { Keyboard } from "../lib/keyboard";

  let { kb, version, fill = false }: { kb: Keyboard; version: number; fill?: boolean } = $props();

  /** Teclas con dos símbolos (5 y %): se muestran los dos, como en un teclado físico. */
  const dual = (k: KeyDef) => !!k.base && !!k.shift && k.shift !== k.base.toUpperCase() && k.base !== " ";
  /** Con ⌘ o ⌃ activos se manda la tecla física: se resalta el símbolo de abajo (el "5" de ⌘⇧5). */
  const shiftLit = () => { void version; return kb.has("shift") && !kb.has("meta") && !kb.has("ctrl") && !kb.has("alt"); };

  const HOLD_MS = 320;      // mantener un modificador = presionarlo de verdad
  const REPEAT_DELAY = 420;
  const REPEAT_EVERY = 65;

  let pressed = $state<Record<number, string>>({}); // pointerId → code (para iluminar)
  let popup = $state<{ x: number; y: number; text: string } | null>(null);
  const timers = new Map<number, { hold?: ReturnType<typeof setTimeout>; rep?: ReturnType<typeof setInterval>; mod?: boolean; held?: boolean; key: KeyDef }>();

  function label(k: KeyDef) {
    void version;
    if (k.label !== undefined) return k.label;
    if (kb.has("alt") && k.alt) return k.alt;
    const upper = kb.has("shift") !== (kb.caps && /^[a-zñç]$/.test(k.base ?? ""));
    return upper ? k.shift ?? k.base : k.base;
  }

  function down(e: PointerEvent, k: KeyDef) {
    e.preventDefault();
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    pressed = { ...pressed, [e.pointerId]: k.code };
    const t: { hold?: ReturnType<typeof setTimeout>; rep?: ReturnType<typeof setInterval>; mod?: boolean; held?: boolean; key: KeyDef } = { key: k };
    timers.set(e.pointerId, t);
    if (k.mod) {
      t.mod = true;
      t.hold = setTimeout(() => { t.held = true; kb.holdMod(k.mod!, true); }, HOLD_MS);
      return;
    }
    kb.press(k, true);
    if (k.base && k.base !== " " && !kb.has("meta") && !kb.has("ctrl")) {
      const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
      popup = { x: r.left + r.width / 2, y: r.top, text: label(k) ?? "" };
    }
    if (k.repeat) {
      t.hold = setTimeout(() => { t.rep = setInterval(() => kb.press(k, true, true), REPEAT_EVERY); }, REPEAT_DELAY);
    }
  }

  function up(e: PointerEvent) {
    const t = timers.get(e.pointerId);
    if (!t) return;
    timers.delete(e.pointerId);
    clearTimeout(t.hold);
    clearInterval(t.rep);
    const { [e.pointerId]: _, ...rest } = pressed;
    pressed = rest;
    popup = null;
    if (t.mod) {
      if (t.held) kb.holdMod(t.key.mod!, false);
      else kb.tapMod(t.key.mod!);
      return;
    }
    kb.press(t.key, false);
  }

  onDestroy(() => { for (const t of timers.values()) { clearTimeout(t.hold); clearInterval(t.rep); } });

  const modClass = (k: KeyDef) => { void version; return k.mod ? kb.mods[k.mod] : k.code === "CapsLock" && kb.caps ? "locked" : "off"; };
  const isDown = (k: KeyDef) => Object.values(pressed).includes(k.code);
</script>

<div class="kb" class:fill role="group" aria-label="Teclado Mac">
  <div class="row fn">
    {#each FN_ROW as k (k.code)}
      <button class="key small" class:down={isDown(k)} style:flex-grow={k.w ?? 1}
        onpointerdown={(e) => down(e, k)} onpointerup={up} onpointercancel={up}>{k.label}</button>
    {/each}
  </div>
  {#each ROWS as row, i (i)}
    <div class="row">
      {#each row as k, j (k.code + j)}
        <button class="key {modClass(k)}" class:small={k.small} class:mod={!!k.mod} class:dead={k.dead}
          class:down={isDown(k)} class:enter-low={k.code === "Enter" && i === 2} class:enter-top={k.code === "Enter" && i === 1}
          style:flex-grow={k.w ?? 1}
          onpointerdown={(e) => down(e, k)} onpointerup={up} onpointercancel={up}>
          {#if dual(k) && !kb.has("alt")}
            <span class="dual"><span class="top" class:lit={shiftLit()}>{k.shift}</span><span class="bot" class:lit={!shiftLit()}>{k.base}</span></span>
          {:else}
            {label(k)}
          {/if}
          {#if k.alt && kb.has("alt") === false && !k.mod && k.base && k.base.length === 1 && /[@#\\|[\]{}~]/.test(k.alt)}<sub>{k.alt}</sub>{/if}
        </button>
      {/each}
    </div>
  {/each}
  {#if kb.dead}<div class="dead-hint">{kb.dead} …</div>{/if}
</div>

{#if popup}
  <div class="popup" style:left="{popup.x}px" style:top="{popup.y}px">{popup.text}</div>
{/if}

<style>
  .kb {
    display: flex; flex-direction: column; gap: 5px; padding: 6px 4px 4px; position: relative;
    touch-action: none; -webkit-user-select: none; user-select: none; -webkit-touch-callout: none;
  }
  .row { display: flex; gap: 4px; }
  .kb.fill { height: 100%; }
  .kb.fill .row { flex: 1 1 0; min-height: 0; }
  .kb.fill .row.fn { flex: .6 1 0; }
  .kb.fill .key, .kb.fill .row.fn .key { height: auto; }
  .kb.fill .key.enter-low { height: auto; margin-top: -5px; }
  .dual { display: flex; flex-direction: column; align-items: center; line-height: 1.05; }
  .dual .top, .dual .bot { font-size: 12px; color: #8e8e93; }
  .dual .lit { font-size: 16px; color: #f2f2f7; }
  .row.fn .key { height: 26px; }
  .key {
    flex: 1 1 0; min-width: 0; height: 40px; padding: 0; border-radius: 6px; position: relative;
    background: #2c2c2f; color: #f2f2f7; font-size: 17px; font-weight: 400; line-height: 1;
    box-shadow: 0 1px 0 rgba(0, 0, 0, .6); display: grid; place-items: center;
  }
  .key:active { opacity: 1; }
  .key.small, .key.mod { font-size: 13px; color: #c7c7cc; }
  .key.mod { background: #222225; }
  .key.down { background: #4a4a4f; }
  .key.sticky { background: #0a84ff; color: #fff; }
  .key.locked { background: #0a84ff; color: #fff; box-shadow: inset 0 0 0 2px #fff; }
  .key.held { background: #0060df; color: #fff; }
  .key.dead { color: #ffd60a; }
  .key.enter-top { border-bottom-left-radius: 0; border-bottom-right-radius: 0; }
  .key.enter-low { border-top-left-radius: 0; border-top-right-radius: 0; margin-top: -5px; height: 45px; }
  sub { position: absolute; right: 4px; bottom: 3px; font-size: 9px; color: #8e8e93; }
  .dead-hint { position: absolute; right: 8px; top: -22px; font-size: 12px; color: #ffd60a; }
  .popup {
    position: fixed; transform: translate(-50%, -110%); min-width: 44px; padding: 8px 12px; border-radius: 10px; z-index: 20;
    background: #4a4a4f; color: #fff; font-size: 28px; text-align: center; pointer-events: none;
    box-shadow: 0 6px 20px rgba(0, 0, 0, .5);
  }
</style>
