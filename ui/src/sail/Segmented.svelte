<script lang="ts">
  let {
    options,
    value = $bindable(0),
    size = 'md',
    label = '',
    onchange,
  }: {
    options: string[]
    value?: number
    size?: 'md' | 'sm'
    label?: string
    onchange?: (i: number) => void
  } = $props()

  function pick(i: number) {
    if (i === value) return
    if (onchange) onchange(i)
    else value = i
  }
</script>

<div class="seg {size}" role="tablist" aria-label={label || undefined}>
  {#each options as label, i (i)}
    <button class="opt" class:on={value === i} type="button" role="tab" aria-selected={value === i} onclick={() => pick(i)}>{label}</button>
  {/each}
</div>

<style>
  .seg {
    display: inline-flex;
    align-items: stretch;
    height: var(--sail-control-h-md);
    padding: 3px;
    gap: 2px;
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-muted);
    flex-shrink: 0;
  }
  .seg.sm {
    height: var(--sail-control-h-sm);
    padding: 2px;
  }
  .opt {
    padding: 0 var(--sail-space-3);
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    font-size: var(--sail-text-sm);
    font-weight: var(--sail-weight-medium);
    line-height: var(--sail-leading-none);
    color: var(--sail-ink-muted);
    white-space: nowrap;
    transition:
      background-color var(--sail-duration-hover-out) var(--sail-ease),
      color var(--sail-duration-hover-out) var(--sail-ease),
      box-shadow var(--sail-duration-hover-out) var(--sail-ease);
  }
  .seg.sm .opt {
    padding: 0 var(--sail-space-2);
    font-size: var(--sail-text-xs);
  }
  .opt:hover:not(.on) { color: var(--sail-ink-strong); transition-duration: 0ms; }
  .opt:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .opt.on {
    background: var(--sail-bg-surface);
    color: var(--sail-ink-strong);
    box-shadow: var(--sail-card-shadow);
  }
  :global(:root[data-theme="dark"]) .opt.on {
    box-shadow: inset 0 0 0 1px var(--sail-surface-border);
  }
</style>
