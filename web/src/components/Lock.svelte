<script lang="ts">
  // Pantalla de bloqueo: Face ID antes de conectar con el Mac. La primera vez se ofrece activarlo.
  import { onMount } from "svelte";
  import { disableLock, enableLock, unlock } from "../lib/lock";

  let { offer, hostName, onUnlocked }: { offer: boolean; hostName: string; onUnlocked: () => void } = $props();
  let busy = $state(false);
  let error = $state("");

  async function tryUnlock() {
    if (busy) return;
    busy = true; error = "";
    try {
      if (await unlock()) onUnlocked();
      else error = "No se pudo verificar. Intenta de nuevo.";
    } catch (e) {
      // NotAllowedError: se canceló, o iOS no dejó pedirlo sin un toque (queda el botón).
      error = (e as Error).name === "NotAllowedError" ? "" : (e as Error).message;
    }
    busy = false;
  }

  async function activate() {
    busy = true; error = "";
    try { await enableLock(); onUnlocked(); }
    catch (e) { error = (e as Error).name === "NotAllowedError" ? "Se canceló." : (e as Error).message; }
    busy = false;
  }

  function skip() { disableLock(); onUnlocked(); }

  // Al abrir se intenta directo; si iOS pide un toque, queda el botón.
  onMount(() => { if (!offer) tryUnlock(); });
</script>

<div class="lock">
  <svg viewBox="0 0 24 24" width="44" height="44" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
    <path d="M5 11h14v10H5z M8 11V7a4 4 0 0 1 8 0v4" />
  </svg>
  {#if offer}
    <h1>Protege el acceso a tu Mac</h1>
    <p>Pide Face ID (o el código del teléfono) al abrir MacBook Duo, y al volver tras más de 5 minutos fuera.</p>
    <button class="primary" disabled={busy} onclick={activate}>Activar Face ID</button>
    <button class="link" disabled={busy} onclick={skip}>Ahora no</button>
  {:else}
    <h1>MacBook Duo</h1>
    <p>{hostName}</p>
    <button class="primary" disabled={busy} onclick={tryUnlock}>Desbloquear con Face ID</button>
  {/if}
  {#if error}<p class="err">{error}</p>{/if}
</div>

<style>
  .lock {
    position: fixed; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px;
    padding: 32px; text-align: center; background: #000; color: var(--text-1);
  }
  svg { color: var(--text-2); margin-bottom: 8px; }
  h1 { font-size: 22px; font-weight: 600; margin: 0; }
  p { margin: 0; max-width: 320px; color: var(--text-2); font-size: 15px; line-height: 1.4; }
  .primary { margin-top: 16px; padding: 13px 28px; border-radius: 14px; font-size: 16px; font-weight: 600; background: #0a84ff; color: #fff; }
  .primary:disabled { opacity: .5; }
  .link { background: none; color: var(--text-2); font-size: 15px; padding: 8px; }
  .err { color: #ff9f0a; font-size: 14px; }
</style>
