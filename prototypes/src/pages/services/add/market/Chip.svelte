<script lang="ts">
  // renderMarketChip: padding 1/6, radius 4, muted bg, 11px/500 muted ink.
  let { label }: { label: string } = $props()
</script>

<span class="chip">{label}</span>

<style>
  .chip { display: inline-flex; align-items: center; padding: 1px 6px; border-radius: 4px; background: var(--sail-bg-muted); font-size: 11px; font-weight: 500; color: var(--sail-ink-muted); white-space: nowrap; flex-shrink: 0; }
</style>
