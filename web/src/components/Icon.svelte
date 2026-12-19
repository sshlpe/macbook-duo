<script lang="ts">
  import { ICONS } from "../lib/icons";
  let { name, size = 18 }: { name?: string; size?: number } = $props();
</script>

{#if name && ICONS[name]}
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
    stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={ICONS[name]} /></svg>
{/if}

<style>
  svg { flex: 0 0 auto; display: block; }
</style>
