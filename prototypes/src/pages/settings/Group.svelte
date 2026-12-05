<script lang="ts">
  // settings.go group(): optional title row over a hairline-divided flush card.
  import type { Snippet } from 'svelte'
  import { FlushCard } from '$lib/sail'
  let { title = '', right, children }: { title?: string; right?: Snippet; children: Snippet } = $props()
</script>

<div class="group">
  {#if title || right}
    <div class="head">
      <span class="title">{title}</span>
      {#if right}<div class="right">{@render right()}</div>{/if}
    </div>
  {/if}
  <FlushCard>{@render children()}</FlushCard>
</div>

<style>
  .group { display: flex; flex-direction: column; width: 100%; gap: 8px; }
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .title { font-size: 13px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; }
  .right { display: flex; align-items: center; gap: 8px; }
</style>
