<script lang="ts">
  // dotColor / textColor are CSS colors, e.g. 'var(--sail-success-dot)'.
  let { label, dotColor, textColor }: { label: string; dotColor: string; textColor: string } = $props()
</script>

<span class="q">
  <span class="d" style:background={dotColor}></span>
  <span class="t" style:color={textColor}>{label}</span>
</span>

<style>
  .q { display: inline-flex; align-items: center; gap: 6px; flex-shrink: 0; white-space: nowrap; }
  .d { width: 6px; height: 6px; border-radius: 999px; flex-shrink: 0; }
  .t { font-size: 12px; font-weight: 500; }
</style>
