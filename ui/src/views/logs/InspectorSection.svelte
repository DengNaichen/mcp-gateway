<script lang="ts">
  import type { Snippet } from 'svelte'
  let { title, status, actions, children }: { title?: string; status?: Snippet; actions?: Snippet; children: Snippet } = $props()
</script>

<div class="section">
  {#if title}
    <div class="arow">
      <div class="al"><span class="sub">{title}</span>{@render status?.()}</div>
      {#if actions}<div class="ar">{@render actions()}</div>{/if}
    </div>
  {/if}
  {@render children()}
</div>

<style>
  .section { display: flex; flex-direction: column; width: 100%; padding-top: var(--sail-space-4); gap: var(--sail-space-1_5); border-top: 1px solid var(--sail-divider); }
  .sub { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); white-space: nowrap; }
  .arow { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .al { display: flex; align-items: center; gap: var(--sail-space-2); }
  .ar { display: flex; align-items: center; gap: var(--sail-space-1_5); }
</style>
