<script lang="ts">
  // renderMarketIcon without a loaded brand asset: the title initial in a 34px tile.
  import type { MarketServer } from '$lib/mock/market'
  let { item }: { item: MarketServer } = $props()
  const initial = $derived(([...item.title.trim()][0] ?? '?').toUpperCase())
</script>

<span class="icon">{initial}</span>

<style>
  .icon { display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0; width: 34px; height: 34px; border-radius: 8px; background: var(--sail-bg-subtle); border: 1px solid var(--sail-border); font-size: 13px; font-weight: 700; color: var(--sail-ink-strong); overflow: hidden; }
</style>
