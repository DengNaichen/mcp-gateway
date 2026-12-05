<script lang="ts">
  // renderClientRowIdentity: brand icon, name, "reveal config" arrow, optional extra (subtitle).
  import type { Snippet } from 'svelte'
  import { t } from '$lib/i18n'
  import { clientIcon, pathArrow } from './icons'
  let { id, name, path, extra }: { id: string; name: string; path: string; extra?: Snippet } = $props()
  const icon = $derived(clientIcon(id))
</script>

<div class="identity">
  {#if icon}<span class="icon">{@html icon}</span>{/if}
  <span class="name ellipsis">{name}</span>
  <!-- Go: RunAsync(openConfigLocation(path)); the prototype has no filesystem. -->
  <button class="reveal" type="button" aria-label={t('ops.open-config-location-for', name)} title={path}>
    <span class="arrow">{@html pathArrow}</span>
  </button>
  {@render extra?.()}
</div>

<style>
  .identity { display: flex; align-items: center; gap: 10px; min-width: 0; flex: 1 1 0; }
  .icon { display: inline-flex; width: 26px; height: 26px; flex-shrink: 0; color: var(--sail-ink-strong); }
  .icon :global(svg) { width: 100%; height: 100%; }
  .name { font-size: 14px; font-weight: 700; color: var(--sail-ink-strong); flex-shrink: 0; }
  .reveal { display: inline-flex; align-items: center; justify-content: center; width: 28px; height: 28px; border-radius: 6px; background: transparent; flex-shrink: 0; }
  .reveal:hover { background: var(--sail-bg-muted); }
  .arrow { display: inline-flex; width: 17px; height: 17px; color: var(--sail-ink-muted); }
  .arrow :global(svg) { width: 100%; height: 100%; }
</style>
