<script lang="ts">
  // settings.go group(): optional title row over a hairline-divided flush card.
  import type { Snippet } from 'svelte'
  import { FlushCard } from '@mcp-gateway/ui/sail'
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
  .group { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-2); }
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .title { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); white-space: nowrap; }
  .right { display: flex; align-items: center; gap: var(--sail-space-2); }
</style>
