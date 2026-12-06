<script lang="ts">
  let { key, value, mono = false }: { key: string; value: string; mono?: boolean } = $props()
</script>

<div class="row">
  <span class="k">{key}</span>
  <span class="v" class:mono>{value}</span>
</div>

<style>
  .row { display: flex; align-items: flex-start; width: 100%; padding: 6px 0; gap: 12px; }
  .k { width: 116px; flex-shrink: 0; font-size: 12px; font-weight: 500; color: var(--sail-ink-muted); }
  .v { flex: 1 1 0; min-width: 0; font-size: 12.5px; line-height: 1.45; color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .v.mono { font-size: 12px; }
</style>
