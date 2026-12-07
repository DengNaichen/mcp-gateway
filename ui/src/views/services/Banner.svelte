<script lang="ts">
  import type { Snippet } from 'svelte'
  import { colorsForTone, type BadgeTone } from '../../sail/index.js'

  let { title, detail, tone, actions }: { title: string; detail: string; tone: BadgeTone; actions?: Snippet } = $props()
  const tc = $derived(colorsForTone(tone))
</script>

{#if title || detail}
  <div class="banner" style:background={tc.bg} style:border-color={tc.border}>
    <div class="text">
      {#if title}<span class="title" style:color={tc.ink}>{title}</span>{/if}
      {#if detail}<span class="detail" style:color={tc.ink}>{detail}</span>{/if}
    </div>
    {#if actions}<div class="acts">{@render actions()}</div>{/if}
  </div>
{/if}

<style>
  .banner { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-3) var(--sail-space-4); gap: var(--sail-space-4); border-radius: var(--sail-radius-md); border: 1px solid; }
  .text { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1); }
  .title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); user-select: text; }
  .detail { font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); user-select: text; overflow-wrap: anywhere; }
  .acts { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-2); }
</style>
