<script lang="ts">
  // Brand icon when available from the shared market icon cache, else the generic server glyph.
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { getMarketIcon, isSvgIconUrl, loadMarketIcon } from '$lib/marketIcons.svelte'

  let { id = '', size = 15 }: { id?: string; size?: number } = $props()

  $effect(() => {
    if (id) loadMarketIcon(id)
  })

  const src = $derived(id ? getMarketIcon(id) : undefined)
  const isSvg = $derived(src ? isSvgIconUrl(src) : false)
</script>

<span class="ico" style:width="{size}px" style:height="{size}px" aria-hidden="true">
  {#if src}
    <img class="img" class:svg={isSvg} {src} alt="" />
  {:else}
    <Icon name="server" {size} />
  {/if}
</span>

<style>
  .ico { display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0; color: var(--sail-ink-muted); }
  .img { width: 100%; height: 100%; border-radius: 3px; object-fit: cover; display: block; }
  .img.svg { object-fit: contain; border-radius: 0; }
</style>
