<script lang="ts">
  // Ajustes que son de este teléfono y no de un computador: cómo se escribe y qué responde al tocar. Por eso están
  // en la lista de computadores y no en los ajustes de la sesión, donde parecían ser de cada uno.
  import { forgetWord, PERSONAL_ACTIVE, personalWords, predictOn, resetCalibration, resetPersonal, setPredict } from "../lib/predict";
  import { haptic, hapticOn, setHaptic, setSound, soundOn, tick } from "../lib/feedback";
  import Icon from "./Icon.svelte";

  let { onClose }: { onClose: () => void } = $props();

  let keySound = $state(soundOn), keyHaptic = $state(hapticOn), predict = $state(predictOn());
  /** Lista de palabras aprendidas; null = cerrada. */
  let words = $state<[string, number][] | null>(null);
  let wipeArmed = $state(false); // "Olvidar todo" pide un segundo toque (sin diálogos del navegador)
</script>

{#snippet yesNo(on: boolean, set: (v: boolean) => void)}
  <button class:on aria-pressed={on} onclick={() => set(true)}>Sí</button>
  <button class:on={!on} aria-pressed={!on} onclick={() => set(false)}>No</button>
{/snippet}

<div class="panel" role="dialog" aria-label={words ? "Mis palabras" : "Ajustes del teléfono"}>
  <div class="head">
    <h2>{words ? `Mis palabras (${words.length})` : "Ajustes del teléfono"}</h2>
    <button class="x" onclick={() => (words ? (words = null) : onClose())} aria-label="Cerrar"><Icon name="close" size={16} /></button>
  </div>
  {#if words}
    <p>Cuentan desde {PERSONAL_ACTIVE} usos (las grises aún no influyen). Toca × para olvidar un error.</p>
    <div class="list">
      {#each words as [w, n] (w)}
        <div class="w" class:idle={n < PERSONAL_ACTIVE}><span>{w}</span><span class="n">{n}</span>
          <button class="x" onclick={() => { forgetWord(w); words = personalWords(); }} aria-label="Olvidar {w}"><Icon name="close" size={12} /></button></div>
      {:else}
        <p>Todavía nada: se aprenden al escribir (cada palabra, cuando escribes la siguiente).</p>
      {/each}
    </div>
    <button class="danger" onclick={() => {
      if (!wipeArmed) { wipeArmed = true; setTimeout(() => (wipeArmed = false), 3000); return; }
      resetCalibration(); resetPersonal(); words = personalWords(); wipeArmed = false; tick();
    }}>{wipeArmed ? "Toca otra vez para borrar" : "Olvidar todo"}</button>
  {:else}
    <p>Valen para todos tus computadores y se guardan solo en este teléfono.</p>
    <div class="label">Ayuda al escribir (puntería y teclas según la palabra)</div>
    <div class="seg">{@render yesNo(predict, (v) => { predict = v; setPredict(v); })}</div>
    <button class="wide" onclick={() => (words = personalWords())}>Mis palabras</button>
    <div class="label">Sonido al tocar una tecla o hacer clic</div>
    <div class="seg">{@render yesNo(keySound, (v) => { keySound = v; setSound(v); if (v) tick(); })}</div>
    <div class="label">Vibración al tocar una tecla</div>
    <div class="seg">{@render yesNo(keyHaptic, (v) => { keyHaptic = v; setHaptic(v); if (v) haptic(); })}</div>
  {/if}
</div>

<style>
  .panel {
    position: fixed; inset: 0; z-index: 30; display: flex; flex-direction: column; gap: 8px; overflow: auto; background: var(--bg);
    padding: calc(env(safe-area-inset-top) + 16px) calc(env(safe-area-inset-right) + 20px) calc(env(safe-area-inset-bottom) + 16px) calc(env(safe-area-inset-left) + 20px);
  }
  .panel > * { width: 100%; max-width: 520px; margin-inline: auto; flex: none; }
  .head { display: flex; align-items: center; justify-content: space-between; }
  h2 { font-size: 20px; margin: 0; }
  p { margin-block: 0 4px; font-size: 13.5px; line-height: 1.4; color: var(--text-2); }
  .label { font-size: 13px; color: var(--text-2); margin-top: 12px; }
  .seg { display: flex; background: var(--bg-3); border-radius: 10px; padding: 2px; }
  .seg button { flex: 1; padding: 9px 8px; font-size: 15px; border-radius: 8px; background: transparent; color: var(--text-2); }
  .seg button.on { background: #636366; color: var(--text-1); }
  .x { padding: 10px; background: none; color: var(--text-2); display: grid; }
  .panel > .list { flex: 1; min-height: 0; overflow: auto; display: grid; grid-template-columns: repeat(auto-fill, minmax(130px, 1fr)); gap: 4px; align-content: start; }
  .w { display: flex; align-items: center; gap: 6px; padding: 4px 4px 4px 10px; background: var(--bg-3); border-radius: 8px; font-size: 14px; }
  .w span:first-child { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .w.idle { color: var(--text-3); }
  .w .x { padding: 4px; }
  .n { font-size: 12px; color: var(--accent); font-variant-numeric: tabular-nums; }
  .danger { color: var(--red); }
</style>
