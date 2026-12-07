<script lang="ts">
  // settings.go monoValue(): 12px monospace, single line, selectable, tooltip with the full value.
  let { value }: { value: string } = $props()
</script>

<span class="mono tnum val" title={value}>{value}</span>

<style>
  .val { color: var(--sail-ink-body); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; user-select: text; }
</style>
