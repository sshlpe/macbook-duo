<script lang="ts">
  // /descargar: la página que se le manda a quien va a instalar Tinybook en su computador. Con el código de
  // invitación en el fragmento (/descargar#invite=ABCD-EFGH-JKLM), muestra las dos cosas que la app pide la primera
  // vez, cada una para copiar en su campo. El fragmento no viaja al servidor: el código no queda en ningún log.
  import { onMount } from "svelte";

  type Platform = "windows" | "mac";
  type Info = Partial<Record<Platform, { version: string; size: number }>>;

  const ua = navigator.userAgent;
  const touch = navigator.maxTouchPoints > 1;
  const isPhone = /iPhone|Android|iPad/.test(ua) || (/Macintosh/.test(ua) && touch);
  let platform = $state<Platform>(/Windows/.test(ua) ? "windows" : "mac");

  const m = /^#invite=([A-Za-z0-9-]{4,64})$/.exec(location.hash);
  const invite = m ? m[1] : "";
  const origin = location.origin;

  let info = $state<Info>({});
  let copied = $state<string | null>(null);
  let infoOpen = $state(false);

  onMount(async () => {
    try { info = await (await fetch("/descargar/info")).json(); } catch {}
  });

  async function copy(text: string, what: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = what;
      setTimeout(() => { if (copied === what) copied = null; }, 2000);
    } catch {}
  }

  const mb = (n: number) => `${Math.round(n / 1e6)} MB`;
  const other: Record<Platform, string> = { windows: "Mac", mac: "Windows" };
</script>

<main>
  <header>
    <img src="/icon-180.png" alt="" width="64" height="64" />
    <h1>Tinybook</h1>
    <p class="sub">Usa tu computador desde el teléfono.</p>
  </header>

  {#if isPhone}
    <section class="card warn">
      <h2>Abre esta página en el computador</h2>
      <p>Tinybook se instala en el computador que quieres usar. Copia este enlace y ábrelo allá:</p>
      <div class="copy">
        <code>{location.href}</code>
        <button onclick={() => copy(location.href, "page")}>{copied === "page" ? "Copiado ✓" : "Copiar"}</button>
      </div>
    </section>
  {/if}

  <section class="card">
    <div class="step">
      <span class="n">1</span>
      <div>
        <h2>Descarga Tinybook para {platform === "windows" ? "Windows" : "Mac"}</h2>
        <a class="button primary" href="/descargar/{platform}">
          Descargar{info[platform] ? ` · ${info[platform]!.version} · ${mb(info[platform]!.size)}` : ""}
        </a>
        {#if platform === "windows"}
          <p>Guárdalo en una carpeta tuya, por ejemplo <b>Documentos\Tinybook</b>. No necesita instalación.</p>
        {:else}
          <p>Para Mac con chip Apple (M1 o posterior) y macOS 14 o más nuevo.</p>
        {/if}
      </div>
    </div>

    <div class="step">
      <span class="n">2</span>
      <div>
        <h2>Ábrelo</h2>
        {#if platform === "windows"}
          <p>Si aparece <b>"Windows protegió tu PC"</b>, elige <b>Más información → Ejecutar de todas formas</b>. Si el antivirus lo bloquea, agrégalo como excepción: la app captura la pantalla y mueve el mouse.</p>
        {:else}
          <p>Abre el DMG y arrastra <b>Tinybook</b> a <b>Aplicaciones</b>. Ábrela desde ahí: macOS la va a bloquear. Ve a <b>Ajustes del Sistema → Privacidad y seguridad</b> y elige <b>Abrir de todas formas</b>.</p>
        {/if}
      </div>
    </div>

    <div class="step">
      <span class="n">3</span>
      <div>
        <h2>Cuando la app lo pida, pega cada cosa en su campo</h2>
        <p class="label">Servidor <span class="sub-label">· tu Worker o este</span></p>
        <div class="copy">
          <code>{origin}</code>
          <button onclick={() => copy(origin, "server")}>{copied === "server" ? "Copiado ✓" : "Copiar"}</button>
        </div>
        <p class="label">
          Código de invitación
          <button class="info" aria-label="Qué es el código de invitación" aria-expanded={infoOpen}
            onclick={() => (infoOpen = !infoOpen)}>i</button>
        </p>
        {#if infoOpen}
          <p class="info-text">Autoriza a usar el Worker: se pide una sola vez, al registrar este computador. Es obligatorio en el Worker de Tinybook; en tu propio Worker, solo si le configuraste uno.</p>
        {/if}
        {#if invite}
          <div class="copy">
            <code>{invite}</code>
            <button onclick={() => copy(invite, "invite")}>{copied === "invite" ? "Copiado ✓" : "Copiar"}</button>
          </div>
        {/if}
        <p>Se hace una sola vez.</p>
        {#if platform === "mac"}
          <p>Después, dale los permisos de <b>Grabación de pantalla</b> y <b>Accesibilidad</b> que pide.</p>
        {/if}
      </div>
    </div>

    <div class="step">
      <span class="n">4</span>
      <div>
        <h2>Empareja el teléfono</h2>
        <p>El computador muestra un código QR. En el teléfono, abre <b>{origin.replace("https://", "")}</b>, agrégala a la pantalla de inicio y, desde la app instalada, escanea el código.</p>
      </div>
    </div>
  </section>

  <p class="switch">
    ¿Es un {other[platform]}?
    <button class="link" onclick={() => (platform = platform === "windows" ? "mac" : "windows")}>Ver los pasos para {other[platform]}</button>
  </p>
</main>

<style>
  main {
    max-width: 560px; margin: 0 auto;
    padding: calc(env(safe-area-inset-top) + 28px) 20px calc(env(safe-area-inset-bottom) + 28px);
  }
  header { text-align: center; margin-bottom: 22px; }
  header img { border-radius: 15px; }
  h1 { font-size: 28px; font-weight: 700; margin: 12px 0 4px; letter-spacing: -.02em; }
  .sub { color: var(--text-2); margin: 0; }
  .card { background: var(--bg-2); border-radius: 16px; padding: 18px; margin-bottom: 14px; }
  .warn { border: 1px solid rgba(255, 214, 10, .35); }
  h2 { font-size: 17px; margin: 0 0 8px; }
  p { color: var(--text-2); line-height: 1.45; font-size: 15px; margin: 8px 0 0; }
  .step { display: flex; gap: 14px; }
  .step + .step { margin-top: 22px; padding-top: 18px; border-top: 1px solid rgba(255, 255, 255, .08); }
  .step > div { flex: 1; min-width: 0; }
  .label { color: var(--text-1); font-size: 13px; font-weight: 600; margin: 12px 0 6px; }
  .sub-label { color: var(--text-2); font-weight: 400; }
  .info {
    width: 18px; height: 18px; min-height: 0; padding: 0; margin-left: 4px; border-radius: 50%; vertical-align: 1px;
    font: italic 600 12px/18px Georgia, serif; background: rgba(255, 255, 255, .14); color: var(--text-1);
  }
  .info-text { font-size: 13px; margin: 0 0 8px; }
  .n {
    flex: none; width: 26px; height: 26px; border-radius: 50%; display: grid; place-items: center;
    background: var(--bg-3); font-weight: 700; font-size: 14px;
  }
  .button {
    display: block; text-align: center; text-decoration: none; color: var(--text-1); font-weight: 600;
    background: var(--bg-3); border-radius: 12px; padding: 12px 18px;
  }
  .button.primary { background: var(--blue); }
  .copy { display: flex; gap: 8px; align-items: stretch; }
  .copy code {
    flex: 1; min-width: 0; overflow-wrap: anywhere; font-size: 14px; padding: 10px 12px; border-radius: 10px;
    background: var(--bg); user-select: all;
  }
  .copy button { flex: none; }
  .switch { text-align: center; font-size: 14px; }
  .link { background: none; padding: 0; color: var(--blue); font-size: 14px; font-weight: 600; }
</style>
