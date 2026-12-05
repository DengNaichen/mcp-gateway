<script lang="ts">
  // SailSelect. Options are labels, or {value, label} pairs (value is what binds).
  // `surface` is the catalog's hand-built trigger: surface fill, hover border.
  type Opt = string | { value: string; label: string }
  let { options, value = $bindable(''), disabled = false, width, label = '', surface = false, onchange }: {
    options: Opt[]; value?: string; disabled?: boolean; width?: number; label?: string; surface?: boolean; onchange?: (v: string) => void
  } = $props()
  const norm = (o: Opt) => (typeof o === 'string' ? { value: o, label: o } : o)
</script>

<span class="wrap" style:width={width ? `${width}px` : undefined} class:fixed={width !== undefined}>
  <select class:surface bind:value {disabled} aria-label={label || undefined} onchange={() => onchange?.(value)}>
    {#each options.map(norm) as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
  </select>
  <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6" /></svg>
</span>

<style>
  .wrap { position: relative; display: inline-flex; align-items: center; min-width: 0; color: var(--sail-ink-muted); }
  .wrap.fixed { flex-shrink: 0; }
  select { appearance: none; -webkit-appearance: none; width: 100%; height: 32px; padding: 0 28px 0 10px; font-size: 12.5px; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-body); outline: none; }
  select.surface { background: var(--sail-bg-surface); color: var(--sail-ink-strong); text-overflow: ellipsis; }
  select.surface:hover:not(:disabled) { background: var(--sail-bg-hover); border-color: var(--sail-border-strong); }
  select:focus { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  select:disabled { opacity: 0.5; }
  svg { position: absolute; right: 9px; pointer-events: none; }
</style>
