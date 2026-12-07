<script lang="ts">
  let { label, dotColor, textColor }: { label: string; dotColor: string; textColor: string } = $props()
</script>

<span class="q">
  <span class="d" style:background={dotColor}></span>
  <span class="t" style:color={textColor}>{label}</span>
</span>

<style>
  .q { display: inline-flex; align-items: center; gap: var(--sail-space-1_5); flex-shrink: 0; white-space: nowrap; }
  .d { width: 6px; height: 6px; border-radius: var(--sail-radius-pill); flex-shrink: 0; }
  .t { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); }
</style>
