<script lang="ts">
  // Pantalla de bloqueo: Face ID antes de conectar con el Mac. La primera vez se ofrece activarlo.
  import { onMount } from "svelte";
  import { enableLock, unlock } from "../lib/lock";

  let { offer, hostName, onUnlocked, onRepair, onCancel, auto = true }: {
    offer: boolean; hostName: string; onUnlocked: () => void; onRepair: () => void;
    /** Volver a la lista de computadores. */
    onCancel?: () => void;
    /** Intentar Face ID al aparecer (no, si ya se intentó desde el toque en la lista y falló). */
    auto?: boolean;
  } = $props();
  let busy = $state(false);
  let error = $state("");
  /** Tras un intento fallido se ofrece la salida: volver a emparejar (exige el QR del Mac, no se salta el bloqueo). */
  let failed = $state(false);
  let confirmRepair = $state(false);

  async function tryUnlock() {
    if (busy) return;
    busy = true; error = "";
    try {
      if (await unlock()) onUnlocked();
      else { error = "No se pudo verificar. Intenta de nuevo."; failed = true; }
    } catch (e) {
      // NotAllowedError: se canceló, o iOS no encontró la llave (p. ej. se borró de Contraseñas).
      error = (e as Error).name === "NotAllowedError" ? "" : (e as Error).message;
      failed = true;
    }
    busy = false;
  }

  async function activate() {
    busy = true; error = "";
    try { await enableLock(); onUnlocked(); }
    catch (e) { error = (e as Error).name === "NotAllowedError" ? "Se canceló." : (e as Error).message; }
    busy = false;
  }


  // Al abrir se intenta directo; si iOS pide un toque, queda el botón.
  onMount(() => { if (!offer && auto) tryUnlock(); });
</script>

<div class="lock">
  <svg viewBox="0 0 24 24" width="44" height="44" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
    <path d="M5 11h14v10H5z M8 11V7a4 4 0 0 1 8 0v4" />
  </svg>
  {#if offer}
    <h1>Protege el acceso a tus computadores</h1>
    <p>Tinybook pide Face ID (o el código del teléfono) al conectarte a un computador, y al volver tras más de 5 minutos fuera.</p>
    <button class="primary" disabled={busy} onclick={activate}>Activar Face ID</button>
  {:else}
    <h1>Tinybook</h1>
    <p>{hostName}</p>
    <button class="primary" disabled={busy} onclick={tryUnlock}>Desbloquear con Face ID</button>
    {#if failed && !confirmRepair}
      <button class="link" onclick={() => (confirmRepair = true)}>¿No funciona Face ID?</button>
    {:else if confirmRepair}
      <p class="small">Si iOS no encuentra la llave de Tinybook (por ejemplo, se borró de Contraseñas), hay que
        emparejar de nuevo: en el computador, menú de Tinybook → Emparejar… y escanear el código.</p>
      <button class="link danger" onclick={onRepair}>Emparejar de nuevo</button>
    {/if}
  {/if}
  {#if error}<p class="err">{error}</p>{/if}
  {#if onCancel}<button class="link" onclick={onCancel}>Volver a la lista</button>{/if}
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
  .small { font-size: 13.5px; color: var(--text-3); margin-top: 8px; }
  .danger { color: #ff453a; }
</style>
