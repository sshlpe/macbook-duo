<script lang="ts">
  // Aviso cuando la app del computador es anterior a esta (protocolo.md §5): el teléfono se actualiza solo con cada
  // deploy y el host no, así que al conectar se compara la revisión del protocolo. Si el host tiene menos, se le
  // ofrece actualizarse antes de usarlo; el permiso lo da este dispositivo, ya autenticado (host.update).
  import { PROTOCOL_REVISION, type HostInfo, type HostUpdateState } from "../lib/protocol.gen";

  let { host, known, update, connected, request }: {
    /** De pair.ok. null: un host anterior a la revisión 2, que no dice quién es. */
    host: HostInfo | null;
    /** Ya llegó pair.ok al menos una vez (antes no se sabe nada del host). */
    known: boolean;
    update: HostUpdateState | null;
    connected: boolean;
    request: (action: "check" | "install") => void;
  } = $props();

  const failed = $derived(update?.state === "failed" || update?.state === "unsupported");
  const outdated = $derived(known && (host === null || host.rev < PROTOCOL_REVISION));
  const name = $derived(host === null ? "el computador" : host.platform === "windows" ? "el PC" : "el Mac");
  const appName = $derived(host?.platform === "windows" ? "Tinybook para Windows" : "Tinybook");
  const key = $derived(host ? `${host.platform}-${host.version}` : "legacy");

  let dismissed = $state<string | null>(null);
  let checkedFor = $state<string | null>(null);
  /** Se pidió instalar: dura hasta que vuelve a conectar con un host al día (o se rinde). */
  let updating = $state(false);
  let updatingSince = 0;
  let done = $state<string | null>(null);
  let stuck = $state(false);

  // Al conectar con un host desactualizado que sabe actualizarse, se busca la versión nueva sin preguntar.
  $effect(() => {
    if (connected && outdated && host?.canUpdate && checkedFor !== key && !updating) {
      checkedFor = key;
      request("check");
    }
  });

  // Volvió después de actualizar.
  $effect(() => {
    if (updating && connected && known && !outdated) {
      updating = false;
      stuck = false;
      done = host?.version ?? "";
      setTimeout(() => (done = null), 5000);
    }
  });

  // Si en 3 minutos no vuelve, se dice en vez de girar para siempre.
  $effect(() => {
    if (!updating) return;
    const t = setInterval(() => { if (Date.now() - updatingSince > 180_000) stuck = true; }, 5000);
    return () => clearInterval(t);
  });

  // Si falla, se vuelve al aviso con el motivo (y Reintentar) en vez de seguir girando.
  $effect(() => { if (updating && failed) updating = false; });

  /** También desde Ajustes → Detalles de conexión (Viewer), aunque el host no esté desactualizado. */
  export function install() {
    updating = true;
    updatingSince = Date.now();
    stuck = false;
    request("install");
  }

  const visible = $derived(
    done !== null
    || (updating && !failed)
    || (outdated && connected && dismissed !== key),
  );
</script>

{#if visible}
  <div class="host-update" role="dialog" aria-live="polite">
    {#if done !== null}
      <p><strong>{name[0].toUpperCase() + name.slice(1)} se actualizó{done ? ` a ${done}` : ""}.</strong></p>
    {:else if updating && stuck}
      <h2>La actualización está tardando</h2>
      <p>{name[0].toUpperCase() + name.slice(1)} no ha vuelto a conectarse. Revisa que {appName} esté abierto; si no, ábrelo a mano.</p>
      <div class="row"><button onclick={() => { updating = false; stuck = false; }}>Cerrar</button></div>
    {:else if updating}
      <div class="spinner"></div>
      <h2>Actualizando {name}…</h2>
      <p>
        {#if update?.state === "downloading"}Descargando {appName} {update.version}.
        {:else}La app se reinicia; la conexión vuelve sola en unos segundos.{/if}
      </p>
    {:else}
      <h2>{name[0].toUpperCase() + name.slice(1)} tiene una versión anterior</h2>
      {#if host === null}
        <p>Esta app del teléfono es más nueva que la de {name}. Para que todo funcione, instala la versión nueva de Tinybook en {name}: desde su menú → <em>Buscar actualizaciones…</em>, o bajándola de github.com/sshlpe/macbook-duo/releases.</p>
      {:else if !host.canUpdate}
        <p>{appName} {host.version} es anterior a esta app y no se puede actualizar a distancia. Actualízalo en {name}.</p>
      {:else if update?.state === "checking" || update === null}
        <p>{appName} {host.version} es anterior a esta app. Buscando la versión nueva…</p>
      {:else if update.state === "available"}
        <p>Hay una versión nueva: {update.version} (tienes {host.version}). La sesión se corta unos segundos mientras se instala y vuelve sola.</p>
        <div class="row">
          <button class="primary" onclick={install}>Actualizar {name}</button>
          <button onclick={() => (dismissed = key)}>Ahora no</button>
        </div>
      {:else if update.state === "current"}
        <p>{appName} {host.version} es la última versión publicada, pero esta app del teléfono es más nueva. Algunas funciones podrían no responder hasta que se publique la versión nueva.</p>
      {:else}
        <p>No se pudo actualizar {name}: {update.message ?? "error desconocido"}.</p>
      {/if}
      {#if update?.state !== "available"}
        <div class="row">
          {#if host?.canUpdate && failed}<button onclick={() => request("check")}>Reintentar</button>{/if}
          <button onclick={() => (dismissed = key)}>Usar igual</button>
        </div>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .host-update {
    position: absolute; left: 50%; top: calc(env(safe-area-inset-top) + 56px); transform: translateX(-50%); z-index: 8;
    width: min(360px, calc(100vw - 24px)); padding: 16px; border-radius: 18px; text-align: center;
    background: rgba(30, 30, 32, .94); backdrop-filter: blur(30px) saturate(1.8); -webkit-backdrop-filter: blur(30px) saturate(1.8);
    box-shadow: 0 10px 40px rgba(0, 0, 0, .5);
  }
  h2 { font-size: 16px; margin: 0 0 8px; }
  p { margin: 0; color: var(--text-2); line-height: 1.4; font-size: 14px; }
  .row { display: flex; gap: 8px; justify-content: center; margin-top: 12px; flex-wrap: wrap; }
  .spinner {
    width: 22px; height: 22px; border-radius: 50%; margin: 0 auto 10px;
    border: 3px solid rgba(255, 255, 255, .15); border-top-color: #fff; animation: spin .8s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }
</style>
