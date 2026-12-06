<script lang="ts">
  // value is the selected index (Go: selected *int).
  let { options, value = $bindable(0), onchange }: { options: string[]; value?: number; onchange?: (i: number) => void } = $props()
  function pick(i: number) {
    value = i
    onchange?.(i)
  }
</script>

<div class="seg" role="tablist">
  {#each options as label, i (i)}
    <button class="opt" class:on={value === i} type="button" role="tab" aria-selected={value === i} onclick={() => pick(i)}>{label}</button>
  {/each}
</div>

<style>
  .seg { display: inline-flex; align-items: stretch; height: 32px; padding: 3px; gap: 2px; border-radius: 6px; background: var(--sail-bg-muted); flex-shrink: 0; }
  .opt { padding: 0 12px; border: 0; border-radius: 4px; background: transparent; font-size: 12.5px; font-weight: 500; color: var(--sail-ink-muted); white-space: nowrap; }
  .opt:hover:not(.on) { color: var(--sail-ink-body); }
  .opt.on { background: var(--sail-bg-surface); color: var(--sail-ink-strong); box-shadow: var(--sail-card-shadow); }
</style>
