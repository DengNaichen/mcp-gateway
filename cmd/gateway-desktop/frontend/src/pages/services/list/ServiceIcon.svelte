<script lang="ts">
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { getMarketIcon, isSvgIconUrl, loadMarketIcon } from '$lib/marketIcons.svelte'

  let { id, name, dotColor = '', disabled = false }: {
    id: string
    name: string
    dotColor?: string
    disabled?: boolean
  } = $props()

  $effect(() => {
    loadMarketIcon(id)
  })

  const src = $derived(getMarketIcon(id))
  const isSvg = $derived(src ? isSvgIconUrl(src) : false)
  const initial = $derived(([...name.trim()][0] ?? '?').toUpperCase())
</script>

<div class="wrap" class:off={disabled}>
  <div class="tile" class:filled={Boolean(src && !isSvg)} aria-hidden="true">
    {#if src && !isSvg}
      <img class="fill" {src} alt="" />
    {:else if src}
      <img class="svg" {src} alt="" />
    {:else if id === 'billing-api'}
      <span class="glyph"><Icon name="server" size={15} /></span>
    {:else}
      <span class="initial">{initial}</span>
    {/if}
  </div>
  {#if dotColor}
    <span class="dot" style:background={dotColor} aria-hidden="true"></span>
  {/if}
</div>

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
  .tile.filled { background: transparent; }
  .off .tile { opacity: 0.55; }
  .fill { width: 100%; height: 100%; object-fit: cover; display: block; }
  .svg { width: 20px; height: 20px; object-fit: contain; display: block; }
  .glyph { display: inline-flex; color: var(--sail-ink-muted); }
  .initial { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); }
  .dot { position: absolute; right: -2px; bottom: -2px; width: 9px; height: 9px; border-radius: var(--sail-radius-pill); border: 2px solid var(--sail-bg-surface); }
</style>
