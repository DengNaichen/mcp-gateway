<script lang="ts" module>
  import type { Component } from 'svelte'

  export type Variant = {
    id: string
    label: string
    /** One line on what this option changes or bets on. */
    note?: string
    component: Component
  }
</script>

<script lang="ts">
  // Shared comparison harness. Variants all render against the current
  // scenario and theme. URL: ?layout=side|stack|single&variant=<id>.
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import DesktopFrame from './DesktopFrame.svelte'

  let {
    variants,
    /** Render each variant inside a scaled desktop window (for whole-app variants). */
    framed = false,
  }: { variants: Variant[]; framed?: boolean } = $props()

  const layout = $derived(route.param('layout', 'side'))
  const selected = $derived(variants.find((v) => v.id === route.param('variant')) ?? variants[0])
  const shown = $derived(layout === 'single' ? [selected] : variants)
</script>

<div class="bar">
  <div class="seg">
    {#each [['side', '并排'], ['stack', '上下'], ['single', '单个']] as [id, label] (id)}
      <button class:on={layout === id} onclick={() => route.setParam('layout', id)}>{label}</button>
    {/each}
  </div>
  {#if layout === 'single'}
    <div class="seg">
      {#each variants as v (v.id)}
        <button class:on={selected.id === v.id} onclick={() => route.setParam('variant', v.id)}>{v.label}</button>
      {/each}
    </div>
  {/if}
</div>

<div class="grid {layout}" style:--cols={shown.length}>
  {#each shown as v (v.id)}
    {@const C = v.component}
    <section class="col">
      <header>
        <strong>{v.label}</strong>
        {#if v.note}<span>{v.note}</span>{/if}
      </header>
      {#if framed}
        <DesktopFrame><C /></DesktopFrame>
      {:else}
        <div class="pane"><C /></div>
      {/if}
    </section>
  {/each}
</div>

<style>
  /* Harness chrome is deliberately neutral so it never reads as product UI. */
  .bar { display: flex; gap: 12px; margin-bottom: 16px; flex-wrap: wrap; }
  .seg { display: inline-flex; border: 1px dashed var(--sail-border-strong); border-radius: 6px; overflow: hidden; }
  .seg button { border: 0; background: none; padding: 4px 10px; font-size: 12px; color: var(--sail-ink-muted); }
  .seg button.on { background: var(--sail-bg-muted); color: var(--sail-ink-strong); font-weight: 600; }
  .grid { display: grid; gap: 24px; }
  .grid.side { grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); }
  .col { min-width: 0; display: flex; flex-direction: column; gap: 8px; }
  .col header { display: flex; gap: 8px; align-items: baseline; font-size: 12px; color: var(--sail-ink-muted); }
  .col header strong { color: var(--sail-ink-strong); font-size: 13px; }
  .pane { border: 1px dashed var(--sail-border-strong); border-radius: 10px; padding: 24px; background: var(--sail-bg-canvas); }
</style>
