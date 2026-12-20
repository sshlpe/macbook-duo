<script lang="ts">
  import { BENCH } from "./lib/bench";
  import { onMount } from "svelte";
  import { clearPairing, createPairing, loadPairing, parsePairingLink, requestPersistence, type Pairing } from "./lib/pairing";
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
  let loading = $state(true);
  let error = $state("");

  async function adopt(text: string): Promise<boolean> {
    const link = parsePairingLink(text);
    if (!link) { error = "Ese enlace no es un código de emparejamiento válido."; return false; }
    error = "";
    pairing = await createPairing(link);
    return true;
  }

  async function forget() {
    await clearPairing();
    pairing = null;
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
{:else if pairing}
  <Viewer {pairing} onForget={forget} />
{:else}
  <Setup onLink={adopt} {error} />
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
