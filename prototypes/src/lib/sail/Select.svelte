<script lang="ts">
  let { options, value = $bindable(''), disabled = false, onchange }: { options: string[]; value?: string; disabled?: boolean; onchange?: (v: string) => void } = $props()
</script>

<span class="wrap">
  <select bind:value {disabled} onchange={() => onchange?.(value)}>
    {#each options as o (o)}<option value={o}>{o}</option>{/each}
  </select>
  <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6" /></svg>
</span>

<style>
  .wrap { position: relative; display: inline-flex; align-items: center; min-width: 0; color: var(--sail-ink-muted); }
  select { appearance: none; -webkit-appearance: none; width: 100%; height: 32px; padding: 0 28px 0 10px; font-size: 12.5px; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-body); outline: none; }
  select:focus { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  select:disabled { opacity: 0.5; }
  svg { position: absolute; right: 9px; pointer-events: none; }
</style>
