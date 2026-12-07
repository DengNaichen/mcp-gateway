<script lang="ts">
  type Opt = string | { value: string; label: string }
  let {
    options,
    value = $bindable(''),
    disabled = false,
    width,
    label = '',
    surface = false,
    onchange,
  }: {
    options: Opt[]
    value?: string
    disabled?: boolean
    width?: number
    label?: string
    surface?: boolean
    onchange?: (v: string) => void
  } = $props()
  const norm = (o: Opt) => (typeof o === 'string' ? { value: o, label: o } : o)
</script>

<span class="wrap" style:width={width ? `${width}px` : undefined} class:fixed={width !== undefined}>
  <select class:surface bind:value {disabled} aria-label={label || undefined} onchange={() => onchange?.(value)}>
    {#each options.map(norm) as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
  </select>
  <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
</span>

<style>
  .wrap { position: relative; display: inline-flex; align-items: center; min-width: 0; color: var(--sail-ink-muted); }
  .wrap.fixed { flex-shrink: 0; }
  select {
    appearance: none;
    -webkit-appearance: none;
    width: 100%;
    height: var(--sail-control-h-md);
    padding: 0 28px 0 var(--sail-space-3);
    font-size: var(--sail-text-sm);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    border: 1px solid var(--sail-border);
    color: var(--sail-ink-strong);
    outline: none;
    transition:
      background-color var(--sail-duration-fast) var(--sail-ease),
      border-color var(--sail-duration-fast) var(--sail-ease),
      box-shadow var(--sail-duration-fast) var(--sail-ease);
  }
  select.surface { background: var(--sail-bg-surface); text-overflow: ellipsis; }
  select:hover:not(:disabled):not(:focus) { background: var(--sail-bg-hover); border-color: var(--sail-border-strong); }
  select:focus { border-color: var(--sail-accent); box-shadow: var(--sail-focus-ring-shadow); }
  select:disabled { opacity: 0.45; cursor: default; }
  svg { position: absolute; right: 9px; pointer-events: none; }
</style>
