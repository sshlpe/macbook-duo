<script lang="ts">
  import { BENCH } from "./lib/bench";
  import { onMount } from "svelte";
  import {
    createPairing, listPairings, loadPairing, parsePairingLink, removePairing, requestPersistence, selectPairing, type Pairing,
  } from "./lib/pairing";
  import Setup from "./components/Setup.svelte";
  import Download from "./components/Download.svelte";
  import Viewer from "./components/Viewer.svelte";
  import Lock from "./components/Lock.svelte";
  import { disableLock, lockPref, lockSupported, RELOCK_MS } from "./lib/lock";

  // Bloqueo (Face ID): mientras está bloqueada no se monta el visor, así que no hay conexión con el Mac.
  let locked = $state(lockSupported() && !BENCH); // obligatorio donde el navegador lo soporta (no en el banco local)
  let hiddenAt = 0;
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") { hiddenAt = Date.now(); return; }
    if (hiddenAt && Date.now() - hiddenAt > RELOCK_MS && lockPref() === "on") locked = true;
  });

  // raw: el objeto se guarda en IndexedDB y lleva CryptoKey; un proxy reactivo no se puede clonar.
  let pairing = $state.raw<Pairing | null>(null);
  /** Todos los computadores emparejados (para elegir en Ajustes). */
  let computers = $state.raw<Pairing[]>([]);
  /** Emparejando otro computador sin soltar el actual (Setup con "Volver"). */
  let adding = $state(false);
  let loading = $state(true);
  let error = $state("");

  async function refresh() { computers = await listPairings(); }

  async function adopt(text: string): Promise<boolean> {
    const link = parsePairingLink(text);
    if (!link) { error = "Ese enlace no es un código de emparejamiento válido."; return false; }
    error = "";
    pairing = await createPairing(link);
    adding = false;
    await refresh();
    return true;
  }

  async function choose(macId: string) {
    const p = computers.find((c) => c.macId === macId);
    if (!p || p.macId === pairing?.macId) return;
    await selectPairing(p);
    pairing = p;
    await refresh();
  }

  /** Olvida el computador actual y pasa al siguiente (o a emparejar, si no queda ninguno). */
  async function forget() {
    if (pairing) await removePairing(pairing.macId);
    await refresh();
    pairing = computers[0] ?? null;
    if (pairing) await selectPairing(pairing);
  }

  onMount(async () => {
    // Enlace abierto directamente (pegado en la barra o escaneado con la Cámara): se adopta y se borra
    // el fragmento para que el secreto no quede en el historial.
    if (location.hash.startsWith("#pair=")) {
      const hash = location.hash;
      history.replaceState(null, "", location.pathname);
      await adopt(hash);
    }
    pairing ??= (await loadPairing()) ?? null;
    await refresh();
    if (pairing) requestPersistence();
    loading = false;
  });
</script>

{#if location.pathname.replace(/\/+$/, "") === "/descargar"}
  <!-- Para instalar la app en el computador: no toca el emparejamiento ni pide Face ID. -->
  <Download />
{:else if loading}
  <div class="center"><div class="spinner"></div></div>
{:else if pairing && locked}
  <Lock offer={lockPref() === "unset"} hostName={pairing.hostName} onUnlocked={() => (locked = false)}
    onRepair={async () => { disableLock(); localStorage.removeItem("lock"); locked = false; await forget(); }} />
{:else if pairing && !adding}
  <!-- Al cambiar de computador se monta un Viewer nuevo: la sesión anterior se cierra en su onDestroy. -->
  {#key pairing.macId}
    <Viewer {pairing} {computers} onForget={forget} onChoose={choose} onAdd={() => { error = ""; adding = true; }} />
  {/key}
{:else}
  <Setup onLink={adopt} {error} onCancel={pairing ? () => (adding = false) : undefined} />
{/if}

<style>
  .center { position: fixed; inset: 0; display: grid; place-items: center; }
  .spinner {
    width: 28px; height: 28px; border-radius: 50%;
    border: 3px solid rgba(255, 255, 255, .15); border-top-color: #fff;
    animation: spin .8s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }
</style>
