<script lang="ts">
  // Segmented at SailControlHeightSm (28px); fill = FillEqually.
  let { options, value = $bindable(0), fill = false, label = '', onchange }: { options: string[]; value?: number; fill?: boolean; label?: string; onchange?: (i: number) => void } = $props()
  function pick(i: number) {
    value = i
    onchange?.(i)
  }
</script>

<div class="seg" class:fill role="tablist" aria-label={label || undefined}>
  {#each options as o, i (i)}
    <button class="opt" class:on={value === i} type="button" role="tab" aria-selected={value === i} onclick={() => pick(i)}>{o}</button>
  {/each}
</div>

<style>
  .seg { display: inline-flex; align-items: stretch; height: 28px; padding: 3px; gap: 2px; border-radius: 6px; background: var(--sail-bg-muted); flex-shrink: 0; }
  .seg.fill { display: flex; width: 100%; height: 32px; }
  .opt { padding: 0 10px; border: 0; border-radius: 4px; background: transparent; font-size: 12px; font-weight: 500; color: var(--sail-ink-muted); white-space: nowrap; }
  .fill .opt { flex: 1 1 0; padding: 0 8px; font-size: 12.5px; }
  .opt:hover:not(.on) { color: var(--sail-ink-body); }
  .opt.on { background: var(--sail-bg-surface); color: var(--sail-ink-strong); box-shadow: var(--sail-card-shadow); }
</style>
