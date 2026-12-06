<script lang="ts">
  // renderMarketIcon without a loaded brand asset: the title initial in a 34px tile.
  import type { MarketServer } from '$data/market'
  let { item }: { item: MarketServer } = $props()
  const initial = $derived(([...item.title.trim()][0] ?? '?').toUpperCase())
</script>

<span class="icon">{initial}</span>

<style>
  .icon { display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0; width: 32px; height: 32px; border-radius: var(--sail-radius-md); background: var(--sail-bg-subtle); border: 1px solid var(--sail-border); font-size: var(--sail-text-sm); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); overflow: hidden; }
</style>
