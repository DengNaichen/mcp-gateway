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
  .row { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 16px; }
  .text { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 3px; }
  h1 { margin: 0; font-size: 21px; font-weight: 700; letter-spacing: -0.2px; color: var(--sail-ink-strong); }
  .sub { font-size: 12.5px; color: var(--sail-ink-muted); }
  .right { display: flex; align-items: center; gap: 8px; }
</style>
