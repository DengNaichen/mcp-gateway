<script lang="ts">
  import type { Snippet } from 'svelte'
  let { title, subtitle = '', right }: { title: string; subtitle?: string; right?: Snippet } = $props()
</script>

<div class="row">
  <div class="text">
    <span class="title">{title}</span>
    {#if subtitle}<span class="sub">{subtitle}</span>{/if}
  </div>
  {#if right}<div class="right">{@render right()}</div>{/if}
</div>

<style>
  .row { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 12px; }
  .text { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 3px; }
  .title { font-size: 15px; font-weight: 600; color: var(--sail-ink-strong); }
  .sub { font-size: 12px; color: var(--sail-ink-muted); }
  .right { display: flex; align-items: center; gap: 8px; }
</style>
