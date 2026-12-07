<script lang="ts">
  let {
    value = $bindable(''),
    placeholder = '',
    type = 'text',
    disabled = false,
    mono = false,
    width,
    ariaLabel = '',
    oninput,
    onkeydown,
  }: {
    value?: string
    placeholder?: string
    type?: string
    disabled?: boolean
    mono?: boolean
    width?: number
    ariaLabel?: string
    oninput?: (e: Event) => void
    onkeydown?: (e: KeyboardEvent) => void
  } = $props()
</script>

<input
  class="input"
  class:mono
  style:width={width ? `${width}px` : undefined}
  {type}
  {placeholder}
  {disabled}
  aria-label={ariaLabel || undefined}
  bind:value
  {oninput}
  {onkeydown}
/>

<style>
  .input {
    width: 100%;
    height: var(--sail-control-h-md);
    padding: 0 var(--sail-space-3);
    font-size: var(--sail-text-sm);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    border: 1px solid var(--sail-border);
    color: var(--sail-ink-strong);
    outline: none;
    transition:
      border-color var(--sail-duration-fast) var(--sail-ease),
      box-shadow var(--sail-duration-fast) var(--sail-ease);
  }
  .input.mono { font-family: var(--sail-font-mono); font-size: var(--sail-text-xs); }
  .input::placeholder { color: var(--sail-ink-faint); }
  .input:hover:not(:disabled):not(:focus) { border-color: var(--sail-border-strong); }
  .input:focus { border-color: var(--sail-accent); box-shadow: var(--sail-focus-ring-shadow); }
  .input:disabled { opacity: 0.45; cursor: default; }
</style>
