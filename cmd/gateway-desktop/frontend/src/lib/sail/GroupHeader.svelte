<script lang="ts">
  // padX is the horizontal padding of the host list rows (Go: padX).
  let { label, count, padX = 20, first = false }: { label: string; count: number; padX?: number; first?: boolean } = $props()
</script>

<div class="row" class:first style:padding-left="{padX}px" style:padding-right="{padX}px">
  <span class="label">{label}</span>
  <span class="count tnum">{count}</span>
</div>

<style>
  .row { display: flex; align-items: baseline; width: 100%; gap: 6px; padding-top: 16px; padding-bottom: 6px; border-top: 1px solid var(--sail-divider); }
  .row.first { padding-top: 14px; border-top: 0; }
  .label { font-size: 11.5px; font-weight: 600; color: var(--sail-ink-muted); white-space: nowrap; }
  .count { font-size: 11.5px; color: var(--sail-ink-faint); white-space: nowrap; }
</style>
