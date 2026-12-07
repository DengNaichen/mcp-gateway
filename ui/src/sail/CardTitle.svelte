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
  .row { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-3); }
  .text { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1); }
  .title {
    font-size: var(--sail-text-md);
    font-weight: var(--sail-weight-semibold);
    letter-spacing: var(--sail-tracking-title);
    line-height: var(--sail-leading-tight);
    color: var(--sail-ink-strong);
  }
  .sub { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .right { display: flex; align-items: center; gap: var(--sail-space-2); }
</style>
