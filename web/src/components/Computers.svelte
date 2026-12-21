<script lang="ts">
  // Lista de computadores emparejados al abrir la app: cuál está prendido y elegir a cuál conectarse.
  // Face ID se pide al elegir (App.svelte), no al abrir.
  import { onDestroy, onMount } from "svelte";
  import { hostStatus, type HostStatus } from "../lib/presence";
  import { displayName, type Pairing } from "../lib/pairing";
  import Icon from "./Icon.svelte";
  import PhoneSettings from "./PhoneSettings.svelte";

  let { computers, onChoose, onForget, onRename, onAdd }: {
    computers: Pairing[];
    onChoose: (p: Pairing) => void;
    onForget: (p: Pairing) => void;
    onRename: (p: Pairing, name: string) => void;
    onAdd: () => void;
  } = $props();

  let status = $state<Record<string, HostStatus>>({});
  /** Computador con el menú ⋯ abierto (macId), y si ya se tocó Olvidar y falta confirmar. */
  let menu = $state<string | null>(null);
  let confirming = $state(false);
  /** Nombre que se está escribiendo (null: no se está cambiando). */
  let newName = $state<string | null>(null);
  let settings = $state(false);
  function toggleMenu(id: string) { menu = menu === id ? null : id; confirming = false; newName = null; }

  let timer: ReturnType<typeof setInterval> | undefined;

  async function poll() {
    if (document.visibilityState !== "visible") return;
    const entries = await Promise.all(computers.map(async (c) => [c.macId, await hostStatus(c)] as const));
    status = Object.fromEntries(entries);
  }

  onMount(() => {
    poll();
    timer = setInterval(poll, 10_000);
    document.addEventListener("visibilitychange", poll);
  });
  onDestroy(() => { clearInterval(timer); document.removeEventListener("visibilitychange", poll); });

  const LABEL: Record<HostStatus, string> = {
    online: "Disponible", busy: "En uso desde otro dispositivo", offline: "Apagado o sin Tinybook abierto", unknown: "Sin respuesta",
  };
  const kind = (c: Pairing) => (c.platform === "windows" ? "PC" : "Mac");
</script>

<main>
  <header>
    <img src="/icon-180.png" alt="" width="56" height="56" />
    <h1>Tus computadores</h1>
  </header>

  <ul>
    {#each computers as c (c.macId)}
      {@const st = status[c.macId]}
      <li>
        <div class="line">
        <button class="row" onclick={() => onChoose(c)}>
          <span class="dot {st ?? 'checking'}"></span>
          <span class="txt">
            <span class="name">{displayName(c)}</span>
            <span class="sub">{kind(c)} · {st ? LABEL[st] : "Revisando…"}</span>
          </span>
        </button>
        <button class="more" onclick={() => toggleMenu(c.macId)} aria-label="Opciones de {displayName(c)}" aria-expanded={menu === c.macId}>⋯</button>
        </div>
        {#if menu === c.macId}
          <div class="menu">
            {#if confirming}
              <p>¿Olvidar <b>{displayName(c)}</b>? Para volver a usarlo tendrás que escanear su código QR otra vez.</p>
              <div class="confirm">
                <button onclick={() => toggleMenu(c.macId)}>Cancelar</button>
                <button class="danger" onclick={() => { menu = null; confirming = false; onForget(c); }}>Olvidar</button>
              </div>
            {:else if newName !== null}
              <form onsubmit={(e) => { e.preventDefault(); onRename(c, newName ?? ""); toggleMenu(c.macId); }}>
                <!-- svelte-ignore a11y_autofocus -->
                <input bind:value={newName} placeholder={c.hostName} maxlength="40" autofocus autocomplete="off" aria-label="Nombre" />
                <p>Solo cambia en este teléfono. Vacío vuelve a <b>{c.hostName}</b>.</p>
                <div class="confirm">
                  <button type="button" onclick={() => (newName = null)}>Cancelar</button>
                  <button class="primary">Guardar</button>
                </div>
              </form>
            {:else}
              <button onclick={() => (newName = displayName(c))}>Cambiar nombre…</button>
              <button class="danger" onclick={() => (confirming = true)}>Olvidar este {kind(c)}…</button>
            {/if}
          </div>
        {/if}
      </li>
    {/each}
  </ul>

  <button class="add" onclick={onAdd}>+ Agregar otro computador</button>
  <button class="add settings" onclick={() => (settings = true)}><Icon name="gear" size={18} /> Ajustes del teléfono</button>
  <p class="hint">Para agregar uno, ábrelo en el computador: <b>{location.host}/descargar</b></p>
</main>
{#if settings}<PhoneSettings onClose={() => (settings = false)} />{/if}

<style>
  main {
    max-width: 520px; margin: 0 auto;
    padding: calc(env(safe-area-inset-top) + 28px) 20px calc(env(safe-area-inset-bottom) + 28px);
  }
  header { text-align: center; margin-bottom: 20px; }
  header img { border-radius: 13px; }
  h1 { font-size: 24px; font-weight: 700; margin: 10px 0 0; letter-spacing: -.02em; }
  ul { list-style: none; margin: 0; padding: 0; background: var(--bg-2); border-radius: 16px; overflow: hidden; }
  li + li { border-top: 1px solid rgba(255, 255, 255, .08); }
  .line { display: flex; align-items: stretch; }
  .row {
    flex: 1; min-width: 0; display: flex; align-items: center; gap: 12px; text-align: left;
    background: none; border-radius: 0; padding: 14px 16px; font-weight: 400;
  }
  .row:active { background: var(--bg-3); }
  .txt { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .name { font-weight: 600; font-size: 16px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { color: var(--text-2); font-size: 13.5px; }
  .more { flex: none; width: 56px; padding: 0; background: none; border-radius: 0; color: var(--text-2); font-size: 22px; }
  .menu { padding: 4px 16px 14px; }
  .menu { display: flex; flex-direction: column; gap: 8px; }
  .menu input { width: 100%; margin-bottom: 8px; }
  .settings { display: flex; align-items: center; justify-content: center; gap: 8px; margin-top: 8px; }
  .settings :global(svg) { color: var(--accent); filter: drop-shadow(0 0 5px var(--accent)); }
  .menu p { margin: 0 0 12px; color: var(--text-2); font-size: 14px; line-height: 1.4; }
  .confirm { display: flex; gap: 10px; }
  .confirm button { flex: 1; }
  .danger { color: var(--red); }
  .dot { flex: none; width: 10px; height: 10px; border-radius: 50%; background: var(--text-3); }
  .dot.online { background: var(--green); }
  .dot.busy { background: var(--accent); box-shadow: 0 0 6px var(--accent); }
  .dot.offline { background: rgba(235, 235, 245, .25); }
  .dot.checking { background: transparent; border: 1.5px solid var(--text-3); }
  .add { width: 100%; margin-top: 14px; }
  .hint { text-align: center; color: var(--text-3); font-size: 13px; line-height: 1.45; }
</style>
