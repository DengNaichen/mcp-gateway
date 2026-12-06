<script lang="ts">
  import type { Snippet } from 'svelte'
  let { title, note = '', right }: { title: string; note?: string; right?: Snippet } = $props()
</script>

<div class="head">
  <div class="left">
    <span class="title ellipsis">{title}</span>
    {#if note}<span class="note ellipsis">{note}</span>{/if}
  </div>
  {#if right}<div class="right">{@render right()}</div>{/if}
</div>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 16px 20px; gap: 12px; border-bottom: 1px solid var(--sail-divider); }
  .left { display: flex; align-items: baseline; flex: 1 1 0; min-width: 0; gap: 10px; }
  .title { font-size: 14.5px; font-weight: 600; color: var(--sail-ink-strong); }
  .note { font-size: 12px; color: var(--sail-ink-muted); }
  .right { display: flex; align-items: center; flex-shrink: 0; gap: 8px; }
</style>
