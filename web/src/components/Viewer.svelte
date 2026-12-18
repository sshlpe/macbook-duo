<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import { Session, type Phase, type Stats } from "../lib/session";
  import type { Pairing } from "../lib/pairing";

  let { pairing, onForget }: { pairing: Pairing; onForget: () => void } = $props();

  let phase = $state<Phase>({ kind: "idle" });
  let stats = $state<Stats>({});
  let video = $state<HTMLVideoElement>();
  let sheet = $state(false);
  let session: Session;

  const labels: Record<string, string> = {
    idle: "Desconectado",
    signaling: "Conectando con el servidor…",
    "waiting-host": "Esperando al Mac. ¿Está abierta la app MacBook Duo?",
    negotiating: "Conectando con el Mac…",
    authenticating: "Verificando este dispositivo…",
  };
  const denied: Record<string, string> = {
    "bad-code": "El código de emparejamiento venció o ya se usó. Genera uno nuevo en el Mac.",
    "unknown-device": "Este Mac ya no reconoce este dispositivo (¿lo revocaste?). Empareja de nuevo.",
    "bad-signature": "La firma de este dispositivo no es válida. Empareja de nuevo.",
    fingerprint: "La conexión no pasó la verificación de seguridad.",
    version: "La app del Mac y la del teléfono no son de la misma versión. Actualiza ambas.",
    timeout: "El Mac cortó porque la verificación tardó demasiado.",
  };

  onMount(() => {
    session = new Session(pairing);
    session.onPhase = (p) => (phase = p);
    session.onStats = (s) => (stats = s);
    session.onStream = (s) => {
      if (!video) return;
      video.srcObject = s;
      if (s) video.play().catch(() => {});
    };
    session.start();
  });
  onDestroy(() => session?.stop());

  function retry() { session.stop(); session.start(); }
  function disconnect() { sheet = false; session.stop(); }
  async function forget() { session.stop(); onForget(); }

  const connected = $derived(phase.kind === "connected");
  const message = $derived(
    phase.kind === "denied" ? denied[phase.reason] ?? "El Mac rechazó la conexión."
    : phase.kind === "error" ? phase.message
    : labels[phase.kind] ?? "",
  );
</script>

<div class="stage">
  <!-- svelte-ignore a11y_media_has_caption -->
  <video bind:this={video} playsinline muted autoplay class:visible={connected}></video>

  {#if !connected}
    <div class="status">
      {#if phase.kind !== "denied" && phase.kind !== "error" && phase.kind !== "idle"}<div class="spinner"></div>{/if}
      <p>{message}</p>
      <p class="host">{pairing.hostName}</p>
      {#if phase.kind === "denied" && (phase.reason === "unknown-device" || phase.reason === "bad-code" || phase.reason === "bad-signature")}
        <button class="primary" onclick={forget}>Emparejar de nuevo</button>
      {:else if phase.kind === "denied" || phase.kind === "error" || phase.kind === "idle"}
        <button class="primary" onclick={retry}>Reintentar</button>
      {/if}
    </div>
  {/if}

  <button class="pill" class:ok={connected} onclick={() => (sheet = !sheet)} aria-label="Estado de la conexión">
    <span class="dot"></span>{connected ? pairing.hostName : "Sin conexión"}
  </button>

  {#if sheet}
    <div class="sheet" role="dialog">
      <h2>{pairing.hostName}</h2>
      <dl>
        <dt>Estado</dt><dd>{connected ? "Conectado" : message}</dd>
        {#if connected}
          <dt>Ruta</dt><dd>{stats.route ?? "—"}</dd>
          <dt>Ida y vuelta de red</dt><dd>{stats.rttMs != null ? `${Math.round(stats.rttMs)} ms` : "—"}</dd>
          <dt>Video</dt><dd>{stats.width ? `${stats.width}×${stats.height} · ${Math.round(stats.fps ?? 0)} fps · ${stats.codec ?? ""}` : "—"}</dd>
          <dt>Bitrate</dt><dd>{stats.kbps != null ? `${(stats.kbps / 1000).toFixed(1)} Mbps` : "—"}</dd>
        {/if}
      </dl>
      <div class="actions">
        {#if connected}<button onclick={disconnect}>Desconectar</button>{:else}<button onclick={retry}>Reconectar</button>{/if}
        <button class="danger" onclick={forget}>Olvidar este Mac</button>
        <button onclick={() => (sheet = false)}>Cerrar</button>
      </div>
    </div>
  {/if}
</div>

<style>
  .stage { position: fixed; inset: 0; background: #000; overflow: hidden; }
  video {
    position: absolute; inset: env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left);
    width: calc(100% - env(safe-area-inset-left) - env(safe-area-inset-right));
    height: calc(100% - env(safe-area-inset-top) - env(safe-area-inset-bottom));
    object-fit: contain; opacity: 0; transition: opacity .25s;
  }
  video.visible { opacity: 1; }
  .status {
    position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: 6px; padding: 24px; text-align: center;
  }
  .status p { margin: 0; color: var(--text-2); max-width: 420px; line-height: 1.4; }
  .status .host { color: var(--text-3); font-size: 13px; margin-bottom: 10px; }
  .spinner {
    width: 26px; height: 26px; border-radius: 50%; margin-bottom: 10px;
    border: 3px solid rgba(255, 255, 255, .15); border-top-color: #fff; animation: spin .8s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }

  .pill {
    position: absolute; top: calc(env(safe-area-inset-top) + 8px); right: calc(env(safe-area-inset-right) + 10px);
    display: flex; align-items: center; gap: 7px; padding: 6px 12px; font-size: 13px; font-weight: 600;
    background: rgba(30, 30, 32, .72); backdrop-filter: blur(20px) saturate(1.6); -webkit-backdrop-filter: blur(20px) saturate(1.6);
    border-radius: 999px; color: var(--text-1); opacity: .9;
  }
  .pill.ok { opacity: .55; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--yellow); }
  .pill.ok .dot { background: var(--green); }

  .sheet {
    position: absolute; top: calc(env(safe-area-inset-top) + 48px); right: calc(env(safe-area-inset-right) + 10px);
    width: min(340px, calc(100vw - 20px)); padding: 16px; border-radius: 18px;
    background: rgba(30, 30, 32, .86); backdrop-filter: blur(30px) saturate(1.8); -webkit-backdrop-filter: blur(30px) saturate(1.8);
    box-shadow: 0 10px 40px rgba(0, 0, 0, .5);
  }
  .sheet h2 { font-size: 16px; margin: 0 0 10px; }
  dl { display: grid; grid-template-columns: auto 1fr; gap: 6px 12px; margin: 0 0 14px; font-size: 13.5px; }
  dt { color: var(--text-3); }
  dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .actions { display: flex; flex-direction: column; gap: 8px; }
  .danger { color: var(--red); }
</style>
