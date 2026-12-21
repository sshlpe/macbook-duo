<script lang="ts">
  // K3: paleta de comandos. Busca por nombre, atajo o palabra clave; tocar ejecuta el atajo en el computador.
  import { onMount } from "svelte";
  import type { Command } from "../lib/keys";
  import Icon from "./Icon.svelte";

  let { commands, onRun, onClose }: { commands: Command[]; onRun: (c: Command) => void; onClose: () => void } = $props();
  let q = $state("");
  let input = $state<HTMLInputElement>();

  const norm = (s: string) => s.toLowerCase().normalize("NFD").replace(/\p{Diacritic}/gu, "");
  const results = $derived.by(() => {
    const words = norm(q).split(/\s+/).filter(Boolean);
    return commands.filter((c) => {
      const hay = norm(`${c.title} ${c.label} ${c.hint} ${c.tags ?? ""}`);
      return words.every((w) => hay.includes(w));
    });
  });

  /** Sin búsqueda, los más usados van arriba como botones grandes. */
  const TOP = ["screenshot", "start", "spotlight", "mission", "app-switch", "copy", "paste", "undo", "redo"];
  const top = $derived(TOP.map((id) => commands.find((c) => c.id === id)!).filter(Boolean).slice(0, 8));
  onMount(() => { /* sin autofocus: abrir el teclado de iOS taparía la lista; se toca el buscador si se quiere */ });
  function run(c: Command) { onRun(c); onClose(); }
</script>

<div class="backdrop" role="presentation" onpointerdown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
  <div class="panel" role="dialog" aria-label="Atajos">
    <div class="search">
      <input bind:this={input} bind:value={q} placeholder="Buscar atajo (captura, copiar, escritorio…)"
        autocomplete="off" autocapitalize="off" spellcheck="false"
        onkeydown={(e) => { if (e.key === "Enter" && results[0]) run(results[0]); if (e.key === "Escape") onClose(); }} />
      <button onclick={onClose}>Cerrar</button>
    </div>
    {#if !q.trim()}
      <div class="tiles">
        {#each top as c (c.id)}
          <button onclick={() => run(c)} title={c.title}><Icon name={c.icon} size={22} /><span>{c.label}</span></button>
        {/each}
      </div>
    {/if}
    <ul>
      {#each results as c (c.id)}
        <li><button onclick={() => run(c)}><span class="ic"><Icon name={c.icon} /></span><span class="t">{c.title}</span><kbd>{c.hint}</kbd></button></li>
      {:else}
        <li class="empty">Sin resultados</li>
      {/each}
    </ul>
  </div>
</div>

<style>
  .backdrop { position: fixed; inset: 0; z-index: 30; background: rgba(0, 0, 0, .45); display: flex; justify-content: center; align-items: flex-start; padding: calc(env(safe-area-inset-top) + 20px) 10px 10px; }
  .panel {
    width: min(560px, 100%); max-height: min(70vh, 560px); display: flex; flex-direction: column; border-radius: 16px; overflow: hidden;
    background: rgba(36, 36, 38, .96); backdrop-filter: blur(30px); -webkit-backdrop-filter: blur(30px); box-shadow: 0 20px 60px rgba(0, 0, 0, .6);
  }
  .search { display: flex; gap: 8px; padding: 10px; border-bottom: 1px solid #3a3a3c; }
  .search input { flex: 1; min-width: 0; }
  .search button { padding: 10px 14px; font-size: 15px; }
  .tiles { display: grid; grid-template-columns: repeat(4, 1fr); gap: 6px; padding: 8px 8px 4px; border-bottom: 1px solid #3a3a3c; }
  .tiles button {
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 5px; height: 62px; padding: 4px;
    border-radius: 12px; background: #2c2c2e; font-size: 12px; font-weight: 500;
  }
  .tiles button:active { background: #0a84ff; }
  .tiles span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 100%; }
  ul { list-style: none; margin: 0; padding: 6px; overflow: auto; }
  li button {
    width: 100%; display: flex; align-items: center; gap: 10px; padding: 11px 12px;
    background: transparent; border-radius: 10px; font-weight: 500; text-align: left;
  }
  li button:active { background: #0a84ff; }
  .ic { width: 22px; display: grid; place-items: center; color: var(--text-2); }
  .t { flex: 1; }
  /* Las teclas quedan como dato secundario: lo que importa es qué hace. */
  kbd { font-family: inherit; font-size: 12px; color: var(--text-3); padding: 2px 6px; border-radius: 6px; white-space: nowrap; border: 1px solid #3a3a3c; }
  .empty { padding: 16px; color: var(--text-3); text-align: center; }
</style>
