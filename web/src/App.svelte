<script lang="ts">
  import { BENCH } from "./lib/bench";
  import { onMount } from "svelte";
  import {
    createPairing, displayName, listPairings, parsePairingLink, removePairing, requestPersistence, savePairing, selectPairing, type Pairing,
  } from "./lib/pairing";
  import Setup from "./components/Setup.svelte";
  import Download from "./components/Download.svelte";
  import Computers from "./components/Computers.svelte";
  import Viewer from "./components/Viewer.svelte";
  import Lock from "./components/Lock.svelte";
  import { clearPassKey, disableLock, lockPref, lockSupported, RELOCK_MS, unlock } from "./lib/lock";

  // Al abrir: la lista de computadores (con cuál está prendido). Face ID se pide al elegir uno, y otra vez al
  // volver a la app tras RELOCK_MS fuera. Mientras está bloqueada no se monta el visor: no hay conexión.
  const needLock = lockSupported() && !BENCH; // obligatorio donde el navegador lo soporta (no en el banco local)

  // raw: el objeto se guarda en IndexedDB y lleva CryptoKey; un proxy reactivo no se puede clonar.
  /** El computador elegido (null: la lista). */
  let pairing = $state.raw<Pairing | null>(null);
  let computers = $state.raw<Pairing[]>([]);
  /** Elegido pero falta Face ID. */
  let locked = $state(false);
  /** La pantalla de bloqueo intenta Face ID sola (no, si ya falló el intento desde el toque en la lista). */
  let lockAuto = $state(true);
  /** Emparejando otro computador (Setup con "Volver"). */
  let adding = $state(false);
  let loading = $state(true);
  let error = $state("");

  let hiddenAt = 0;
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") { hiddenAt = Date.now(); return; }
    if (pairing && !locked && hiddenAt && Date.now() - hiddenAt > RELOCK_MS && needLock && lockPref() === "on") {
      clearPassKey();
      lockAuto = true;
      locked = true;
    }
  });

  async function refresh() { computers = await listPairings(); }

  /** Tocar un computador de la lista. Face ID va aquí, dentro del toque (iOS lo exige para no pedir otro). */
  async function choose(p: Pairing) {
    error = "";
    if (needLock) {
      if (lockPref() !== "on") { lockAuto = true; locked = true; pairing = p; return; } // primera vez: activarlo
      let ok = false;
      try { ok = await unlock(); } catch {}
      if (!ok) { lockAuto = false; locked = true; pairing = p; return; } // queda el botón para reintentar
    }
    await open(p);
  }

  async function open(p: Pairing) {
    locked = false;
    await selectPairing(p);
    pairing = p;
    await refresh();
  }

  function back() { clearPassKey(); pairing = null; locked = false; refresh(); }

  async function adopt(text: string): Promise<boolean> {
    const link = parsePairingLink(text);
    if (!link) { error = "Ese enlace no es un código de emparejamiento válido."; return false; }
    error = "";
    const p = await createPairing(link);
    adding = false;
    await refresh();
    // Recién emparejado: se conecta enseguida (así el computador confirma el registro), con Face ID si corresponde.
    pairing = p;
    lockAuto = true;
    locked = needLock;
    return true;
  }

  /** Nombre propio para un computador, solo en este teléfono (vacío: el original). */
  async function rename(p: Pairing, name: string) {
    await savePairing({ ...p, alias: name.trim() || undefined });
    await refresh();
  }

  /** Olvidar uno desde la lista (ya confirmado ahí). */
  async function forgetOne(p: Pairing) {
    await removePairing(p.macId);
    await refresh();
  }

  /** Olvida el computador elegido y vuelve a la lista (o a emparejar, si no queda ninguno). */
  async function forget() {
    if (pairing) await removePairing(pairing.macId);
    pairing = null;
    locked = false;
    await refresh();
  }

  onMount(async () => {
    // Enlace abierto directamente (pegado en la barra o escaneado con la Cámara): se adopta y se borra
    // el fragmento para que el secreto no quede en el historial.
    await refresh();
    if (location.hash.startsWith("#pair=")) {
      const hash = location.hash;
      history.replaceState(null, "", location.pathname);
      await adopt(hash);
    }
    if (computers.length) requestPersistence();
    loading = false;
  });

  // Un enlace de emparejamiento abierto con la app ya abierta solo cambia el fragmento: no recarga la página.
  window.addEventListener("hashchange", () => {
    if (!location.hash.startsWith("#pair=")) return;
    const hash = location.hash;
    history.replaceState(null, "", location.pathname);
    adopt(hash);
  });
</script>

{#if location.pathname.replace(/\/+$/, "") === "/descargar"}
  <!-- Para instalar la app en el computador: no toca el emparejamiento ni pide Face ID. -->
  <Download />
{:else if loading}
  <div class="center"><div class="spinner"></div></div>
{:else if adding || computers.length === 0}
  <Setup onLink={adopt} {error} onCancel={computers.length ? () => { adding = false; error = ""; } : undefined} />
{:else if pairing && locked}
  <Lock offer={lockPref() === "unset"} auto={lockAuto} hostName={displayName(pairing)} onUnlocked={() => open(pairing!)}
    onCancel={back}
    onRepair={async () => { disableLock(); localStorage.removeItem("lock"); await forget(); }} />
{:else if pairing}
  <!-- Al cambiar de computador se monta un Viewer nuevo: la sesión anterior se cierra en su onDestroy. -->
  {#key pairing.macId}
    <Viewer {pairing} onForget={forget} onBack={back} />
  {/key}
{:else}
  <Computers {computers} onChoose={choose} onForget={forgetOne} onRename={rename} onAdd={() => { error = ""; adding = true; }} />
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
