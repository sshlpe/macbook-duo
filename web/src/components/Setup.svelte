<script lang="ts">
  import { onDestroy, tick } from "svelte";
  import { startScanner, type Scanner } from "../lib/qrscan";

  let { onLink, error, onCancel }: {
    onLink: (text: string) => Promise<boolean>;
    error: string;
    /** Agregando otro computador: vuelve al que ya estaba. */
    onCancel?: () => void;
  } = $props();

  const standalone = matchMedia("(display-mode: standalone)").matches;
  let scanning = $state(false);
  let scanError = $state("");
  let pasted = $state("");
  let video = $state<HTMLVideoElement>();
  let scanner: Scanner | null = null;

  async function scan() {
    scanError = "";
    scanning = true;
    await tick();
    try {
      scanner = await startScanner(video!, (text) => {
        if (!text.includes("#pair=")) return false;
        scanning = false;
        onLink(text);
        return true;
      });
    } catch (e) {
      scanning = false;
      scanError = "No se pudo abrir la cámara. Revisa el permiso en Ajustes → Apps → Safari → Cámara, o pega el enlace.";
    }
  }

  function cancelScan() {
    scanner?.stop();
    scanner = null;
    scanning = false;
  }

  async function paste() {
    try { pasted = await navigator.clipboard.readText(); } catch {}
    if (pasted) await onLink(pasted);
  }

  onDestroy(() => scanner?.stop());
</script>

<main>
  <header>
    <img src="/icon-180.png" alt="" width="64" height="64" />
    <h1>Tinybook</h1>
    <p class="sub">Usa tu computador desde el teléfono.</p>
  </header>

  {#if !standalone && !onCancel}
    <section class="card warn">
      <h2>Primero, instala la app</h2>
      <ol>
        <li>Toca <b>Compartir</b> en la barra de Safari.</li>
        <li>Elige <b>Agregar a pantalla de inicio</b>.</li>
        <li>Abre <b>Tinybook</b> desde el ícono y empareja desde ahí.</li>
      </ol>
      <p class="hint">La app instalada no comparte datos con Safari: si emparejas aquí, tendrás que volver a hacerlo en la app.</p>
    </section>
  {/if}

  <section class="card">
    <h2>{onCancel ? "Agregar otro computador" : "Emparejar con tu computador"}</h2>
    <p>En el computador, abre el menú de <b>Tinybook</b> (en la barra de menú del Mac, o en el ícono junto al reloj en Windows) y elige <b>Emparejar…</b></p>
    <button class="primary" onclick={scan}>Escanear el código QR</button>

    <div class="or">o</div>
    <div class="paste">
      <input bind:value={pasted} placeholder="Pega aquí el enlace" autocapitalize="off" autocomplete="off" spellcheck="false" />
      <button onclick={() => (pasted ? onLink(pasted) : paste())}>{pasted ? "Usar" : "Pegar"}</button>
    </div>
    {#if error || scanError}<p class="error">{error || scanError}</p>{/if}
  </section>

  {#if onCancel}<button class="back" onclick={onCancel}>Volver</button>{/if}

  <p class="install">¿Todavía no tienes Tinybook en el computador? Abre <b>{location.host}/descargar</b> en el computador.</p>
</main>

{#if scanning}
  <div class="scanner">
    <!-- svelte-ignore a11y_media_has_caption -->
    <video bind:this={video} playsinline muted></video>
    <div class="frame"></div>
    <p>Apunta al código QR de la pantalla del computador</p>
    <button onclick={cancelScan}>Cancelar</button>
  </div>
{/if}

<style>
  main {
    max-width: 520px; margin: 0 auto;
    padding: calc(env(safe-area-inset-top) + 28px) 20px calc(env(safe-area-inset-bottom) + 28px);
  }
  header { text-align: center; margin-bottom: 22px; }
  header img { border-radius: 15px; }
  h1 { font-size: 28px; font-weight: 700; margin: 12px 0 4px; letter-spacing: -.02em; }
  .sub { color: var(--text-2); margin: 0; }
  .card { background: var(--bg-2); border-radius: 16px; padding: 18px; margin-bottom: 14px; }
  .card h2 { font-size: 17px; margin: 0 0 8px; }
  .card p, .card li { color: var(--text-2); line-height: 1.45; font-size: 15px; }
  .card ol { padding-left: 20px; margin: 8px 0; }
  .warn { border: 1px solid rgba(255, 214, 10, .35); }
  .hint { font-size: 13px !important; margin-bottom: 0; }
  .primary { width: 100%; margin-top: 8px; }
  .or { text-align: center; color: var(--text-3); margin: 14px 0; font-size: 13px; }
  .paste { display: flex; gap: 8px; }
  .paste input { flex: 1; min-width: 0; }
  .back { width: 100%; margin-bottom: 14px; }
  .install { text-align: center; color: var(--text-3); font-size: 13px; line-height: 1.45; }
  .error { color: var(--red) !important; font-size: 14px !important; margin: 12px 0 0; }

  .scanner { position: fixed; inset: 0; background: #000; z-index: 10; display: grid; place-items: center; }
  .scanner video { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  .frame {
    position: relative; width: min(64vw, 64vh); aspect-ratio: 1; border-radius: 22px;
    box-shadow: 0 0 0 100vmax rgba(0, 0, 0, .5); border: 3px solid rgba(255, 255, 255, .9);
  }
  .scanner p {
    position: absolute; top: calc(env(safe-area-inset-top) + 24px); left: 0; right: 0;
    text-align: center; font-weight: 600; margin: 0;
  }
  .scanner button { position: absolute; bottom: calc(env(safe-area-inset-bottom) + 28px); }
</style>
