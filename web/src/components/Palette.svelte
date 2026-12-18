<script lang="ts">
  // K3: paleta de comandos. Busca por nombre, atajo o palabra clave; tocar ejecuta el atajo en el Mac.
  import { onMount } from "svelte";
  import { COMMANDS, type Command } from "../lib/keys";

  let { onRun, onClose }: { onRun: (c: Command) => void; onClose: () => void } = $props();
  let q = $state("");
  let input = $state<HTMLInputElement>();

  const norm = (s: string) => s.toLowerCase().normalize("NFD").replace(/\p{Diacritic}/gu, "");
  const results = $derived.by(() => {
    const words = norm(q).split(/\s+/).filter(Boolean);
    return COMMANDS.filter((c) => {
      const hay = norm(`${c.title} ${c.hint} ${c.tags ?? ""}`);
      return words.every((w) => hay.includes(w));
    });
  });

  onMount(() => { /* sin autofocus: abrir el teclado de iOS taparía la lista; se toca el buscador si se quiere */ });
  function run(c: Command) { onRun(c); onClose(); }
</script>

<div class="backdrop" role="presentation" onpointerdown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
  <div class="panel" role="dialog" aria-label="Comandos">
    <div class="search">
      <input bind:this={input} bind:value={q} placeholder="Buscar comando (captura, copiar, escritorio…)"
        autocomplete="off" autocapitalize="off" spellcheck="false"
        onkeydown={(e) => { if (e.key === "Enter" && results[0]) run(results[0]); if (e.key === "Escape") onClose(); }} />
      <button onclick={onClose}>Cerrar</button>
    </div>
    <ul>
      {#each results as c (c.id)}
        <li><button onclick={() => run(c)}><span>{c.title}</span><kbd>{c.hint}</kbd></button></li>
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
  ul { list-style: none; margin: 0; padding: 6px; overflow: auto; }
  li button {
    width: 100%; display: flex; justify-content: space-between; align-items: center; gap: 10px; padding: 11px 12px;
    background: transparent; border-radius: 10px; font-weight: 500; text-align: left;
  }
  li button:active { background: #0a84ff; }
  kbd { font-family: inherit; font-size: 13px; color: var(--text-2); background: #3a3a3c; padding: 3px 8px; border-radius: 6px; white-space: nowrap; }
  .empty { padding: 16px; color: var(--text-3); text-align: center; }
</style>
