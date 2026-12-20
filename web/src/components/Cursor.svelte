<script lang="ts">
  // Cursor del Mac dibujado en el teléfono (no viene en el video). x, y: px dentro de .screen.
  // scale: px de pantalla por punto del Mac, para que mida lo mismo que en el Mac respecto del contenido
  // (los SVG están dibujados a 1 punto = 1 px; el punto caliente queda en el origen del div).
  let { x, y, shape, scale = 1 }: { x: number; y: number; shape: string; scale?: number } = $props();
</script>

<div class="cursor" style:transform="translate({x}px, {y}px) scale({scale})">
  {#if shape === "ibeam"}
    <svg width="12" height="20" viewBox="0 0 12 20" style="margin:-10px 0 0 -6px">
      <path d="M2 1h3l1 1 1-1h3M6 2v16M2 19h3l1-1 1 1h3" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round" />
      <path d="M2 1h3l1 1 1-1h3M6 2v16M2 19h3l1-1 1 1h3" fill="none" stroke="#000" stroke-width="1.3" stroke-linecap="round" />
    </svg>
  {:else if shape === "hand"}
    <svg width="18" height="20" viewBox="0 0 18 20" style="margin:-1px 0 0 -6px">
      <path d="M6 1.5c.9 0 1.5.6 1.5 1.5v6l.2-.1V7.5c0-.9.6-1.4 1.4-1.4s1.4.6 1.4 1.4v1.3c.2-.8.7-1.2 1.4-1.2.8 0 1.4.6 1.4 1.4v1.2c.2-.6.7-1 1.3-1 .8 0 1.3.6 1.3 1.4v3.6c0 3-2 5.3-5.2 5.3H9.2c-1.8 0-3-.8-4-2.1l-3.3-4.6c-.5-.7-.4-1.6.3-2 .6-.4 1.4-.3 1.9.3L4.5 12V3c0-.9.6-1.5 1.5-1.5z" fill="#fff" stroke="#000" stroke-width="1.1" />
    </svg>
  {:else}
    <svg width="14" height="22" viewBox="0 0 14 22">
      <path d="M1 1v17.5l4.3-4.1 2.8 6.4 2.9-1.3-2.7-6.3h5.9z" fill="#000" stroke="#fff" stroke-width="1.3" stroke-linejoin="round" />
    </svg>
  {/if}
</div>

<style>
  .cursor {
    position: absolute; left: 0; top: 0; transform-origin: 0 0; pointer-events: none; z-index: 2; will-change: transform;
    filter: drop-shadow(0 1px 1.5px rgba(0, 0, 0, .45));
  }
  svg { display: block; }
</style>
