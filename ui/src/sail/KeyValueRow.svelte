<script lang="ts">
  let { key, value, mono = false }: { key: string; value: string; mono?: boolean } = $props()
</script>

<div class="row">
  <span class="k">{key}</span>
  <span class="v" class:mono>{value}</span>
</div>

<style>
  .row { display: flex; align-items: flex-start; width: 100%; padding: var(--sail-space-1_5) 0; gap: var(--sail-space-3); }
  .k { width: 116px; flex-shrink: 0; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); }
  .v { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .v.mono { font-size: var(--sail-text-xs); }
</style>
