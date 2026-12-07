<script lang="ts">
  import Icon from '../../core/Icon.svelte'
  import type { IconName } from '../../core/icons.js'

  let { name, src, compact = false, glyph, dotColor = '', disabled = false }: {
    name: string; src?: string; compact?: boolean; glyph?: IconName; dotColor?: string; disabled?: boolean
  } = $props()
  const isSvg = $derived(src?.startsWith('data:image/svg+xml') || src?.toLowerCase().endsWith('.svg'))
  const initial = $derived(([...name.trim()][0] ?? '?').toUpperCase())
</script>

<span class="wrap" class:off={disabled}>
  <span class="tile" class:compact class:filled={Boolean(src && !isSvg)} aria-hidden="true">
    {#if src && !isSvg}
      <img class="fill" {src} alt="" />
    {:else if src}
      <img class="svg" {src} alt="" />
    {:else if glyph}
      <span class="glyph"><Icon name={glyph} size={15} /></span>
    {:else}
      <span class="initial">{initial}</span>
    {/if}
  </span>
  {#if dotColor}
    <span class="dot" style:background={dotColor} aria-hidden="true"></span>
  {/if}
</span>

<style>
  .wrap { position: relative; display: inline-flex; flex-shrink: 0; }
  .tile {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    border-radius: var(--sail-radius-md);
    background: var(--sail-bg-subtle);
    color: var(--sail-ink-strong);
    overflow: hidden;
  }
  .tile.compact { width: 15px; height: 15px; background: transparent; border-radius: 0; }
  .compact .fill { border-radius: 3px; }
  .compact .svg { width: 100%; height: 100%; }
  .tile.filled { background: transparent; }
  .off .tile { opacity: 0.55; }
  .fill { width: 100%; height: 100%; object-fit: cover; display: block; }
  .svg { width: 20px; height: 20px; object-fit: contain; display: block; }
  .glyph { display: inline-flex; color: var(--sail-ink-muted); }
  .initial { font-size: var(--service-initial-size, var(--sail-text-xs)); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); }
  .dot { position: absolute; right: -2px; bottom: -2px; width: 9px; height: 9px; border-radius: var(--sail-radius-pill); border: 2px solid var(--sail-bg-surface); }
</style>
