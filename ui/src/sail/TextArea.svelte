<script lang="ts">
  let {
    value = $bindable(''),
    placeholder = '',
    rows = 3,
    disabled = false,
    mono = false,
    minHeight,
    ariaLabel = '',
    oninput,
    onkeydown,
  }: {
    value?: string
    placeholder?: string
    rows?: number
    disabled?: boolean
    mono?: boolean
    minHeight?: number
    ariaLabel?: string
    oninput?: (e: Event) => void
    onkeydown?: (e: KeyboardEvent) => void
  } = $props()
</script>

<textarea
  class="ta"
  class:mono
  style:min-height={minHeight ? `${minHeight}px` : undefined}
  {rows}
  {placeholder}
  {disabled}
  aria-label={ariaLabel || undefined}
  bind:value
  {oninput}
  {onkeydown}
></textarea>

<style>
  .ta {
    width: 100%;
    padding: var(--sail-space-2) var(--sail-space-3);
    font-size: var(--sail-text-sm);
    line-height: var(--sail-leading-normal);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    border: 1px solid var(--sail-border);
    color: var(--sail-ink-strong);
    outline: none;
    resize: vertical;
    transition:
      border-color var(--sail-duration-fast) var(--sail-ease),
      box-shadow var(--sail-duration-fast) var(--sail-ease);
  }
  .ta.mono { font-family: var(--sail-font-mono); font-size: var(--sail-text-xs); line-height: var(--sail-leading-relaxed); }
  .ta::placeholder { color: var(--sail-ink-faint); }
  .ta:hover:not(:disabled):not(:focus) { border-color: var(--sail-border-strong); }
  .ta:focus { border-color: var(--sail-accent); box-shadow: var(--sail-focus-ring-shadow); }
  .ta:disabled { opacity: 0.45; cursor: default; }
</style>
