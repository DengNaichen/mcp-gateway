<script lang="ts">
  let { label, count, padX = 20, first = false }: { label: string; count: number; padX?: number; first?: boolean } = $props()
</script>

<div class="row" class:first style:padding-left="{padX}px" style:padding-right="{padX}px">
  <span class="label">{label}</span>
  <span class="count tnum">{count}</span>
</div>

<style>
  .row {
    display: flex;
    align-items: baseline;
    width: 100%;
    gap: var(--sail-space-1_5);
    padding-top: var(--sail-space-4);
    padding-bottom: var(--sail-space-2);
    border-top: 1px solid var(--sail-divider);
  }
  .row.first { padding-top: var(--sail-space-3); border-top: 0; }
  .label {
    font-size: var(--sail-text-2xs);
    font-weight: var(--sail-weight-medium);
    letter-spacing: var(--sail-tracking-eyebrow);
    color: var(--sail-ink-muted);
    white-space: nowrap;
  }
  .count { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; }
</style>
