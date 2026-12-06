<script lang="ts">
  // renderMarketChip: padding 1/6, radius 4, muted bg, 11px/500 muted ink.
  let { label }: { label: string } = $props()
</script>

<span class="chip">{label}</span>

<style>
  .chip { display: inline-flex; align-items: center; padding: 2px var(--sail-space-1_5); border-radius: var(--sail-radius-xs); background: var(--sail-bg-muted); font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); white-space: nowrap; flex-shrink: 0; }
</style>
