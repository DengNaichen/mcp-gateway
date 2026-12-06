<script lang="ts">
  // settings.go row(): label/hint column + right controls (max 60%), hairline above all but the first.
  import type { Snippet } from 'svelte'
  let { label, hint = '', first = false, right }: { label: string; hint?: string; first?: boolean; right?: Snippet } = $props()
</script>

<div class="row" class:first>
  <div class="text">
    <span class="label">{label}</span>
    {#if hint}<span class="hint">{hint}</span>{/if}
  </div>
  {#if right}<div class="right">{@render right()}</div>{/if}
</div>

<style>
  .row { display: flex; align-items: center; width: 100%; min-height: 52px; padding: var(--sail-space-3) var(--sail-space-4); gap: var(--sail-space-4); border-top: 1px solid var(--sail-divider); }
  .row.first { border-top: 0; }
  .text { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .label { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .hint { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .right { display: flex; align-items: center; flex-shrink: 0; max-width: 60%; gap: var(--sail-space-2); min-width: 0; }
</style>
