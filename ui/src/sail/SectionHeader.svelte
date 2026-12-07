<script lang="ts">
  import type { Snippet } from 'svelte'
  let { title, subtitle = '', right }: { title: string; subtitle?: string; right?: Snippet } = $props()
</script>

<div class="row">
  <div class="text">
    <h1>{title}</h1>
    {#if subtitle}<span class="sub">{subtitle}</span>{/if}
  </div>
  {#if right}<div class="right">{@render right()}</div>{/if}
</div>

<style>
  .row { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-4); }
  .text { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1); }
  h1 {
    margin: 0;
    font-family: var(--sail-font-display);
    font-size: var(--sail-text-xl);
    font-weight: var(--sail-weight-semibold);
    line-height: var(--sail-leading-tight);
    letter-spacing: var(--sail-tracking-display);
    color: var(--sail-ink-strong);
  }
  .sub { font-size: var(--sail-text-sm); color: var(--sail-ink-muted); }
  .right { display: flex; align-items: center; gap: var(--sail-space-2); flex-shrink: 0; }
</style>
