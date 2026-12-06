<script lang="ts">
  import type { MarketServer } from '$data/market'
  import { getMarketIcon, isSvgIconUrl, loadMarketIcon } from '$lib/marketIcons.svelte'

  let { item }: { item: MarketServer } = $props()

  $effect(() => {
    loadMarketIcon(item.id, item.icon ?? '')
  })

  const src = $derived(getMarketIcon(item.id, item.icon ?? ''))
  const isSvg = $derived(src ? isSvgIconUrl(src) : false)
  const initial = $derived(([...item.title.trim()][0] ?? '?').toUpperCase())
</script>

<span class="icon" class:filled={Boolean(src && !isSvg)} aria-hidden="true">
  {#if src && !isSvg}
    <img class="fill" {src} alt="" />
  {:else if src}
    <img class="svg" {src} alt="" />
  {:else}
    {initial}
  {/if}
</span>

<style>
  .icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    width: 32px;
    height: 32px;
    border-radius: var(--sail-radius-md);
    background: var(--sail-bg-subtle);
    font-size: var(--sail-text-sm);
    font-weight: var(--sail-weight-semibold);
    color: var(--sail-ink-strong);
    overflow: hidden;
  }
  .icon.filled {
    background: transparent;
  }
  .fill {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
  .svg {
    width: 20px;
    height: 20px;
    object-fit: contain;
    display: block;
  }
</style>
