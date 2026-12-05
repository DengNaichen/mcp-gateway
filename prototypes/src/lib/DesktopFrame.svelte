<script lang="ts">
  // A desktop-window-sized box (default 1280×820) scaled down to fit its
  // container, so whole-app variants can sit side by side at true layout size.
  import type { Snippet } from 'svelte'

  let { width = 1280, height = 820, children }: { width?: number; height?: number; children: Snippet } = $props()

  let box = $state<HTMLDivElement>()
  let avail = $state(1280)
  $effect(() => {
    if (!box) return
    const ro = new ResizeObserver(([e]) => (avail = e.contentRect.width))
    ro.observe(box)
    return () => ro.disconnect()
  })
  const scale = $derived(Math.min(1, avail / width))
</script>

<div class="fit" bind:this={box} style:height="{height * scale}px">
  <div class="frame" style:width="{width}px" style:height="{height}px" style:zoom={scale}>
    {@render children()}
  </div>
</div>

<style>
  .fit { width: 100%; }
  .frame {
    border-radius: 10px; overflow: hidden; border: 1px solid var(--sail-border);
    box-shadow: var(--sail-floating-shadow); background: var(--sail-bg-canvas);
  }
</style>
