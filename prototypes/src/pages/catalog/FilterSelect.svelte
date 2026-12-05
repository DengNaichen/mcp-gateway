<script lang="ts">
  // catalogRenderSelect: value/label select, 156 wide, control height 32.
  let { options, value = $bindable('all'), width = 156, label = '' }: { options: { value: string; label: string }[]; value?: string; width?: number; label?: string } = $props()
</script>

<span class="wrap" style:width="{width}px">
  <select bind:value aria-label={label || undefined}>
    {#each options as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
  </select>
  <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6" /></svg>
</span>

<style>
  .wrap { position: relative; display: inline-flex; align-items: center; color: var(--sail-ink-muted); flex-shrink: 0; }
  select { appearance: none; -webkit-appearance: none; width: 100%; height: 32px; padding: 0 28px 0 10px; font-size: 12.5px; border-radius: 6px; background: var(--sail-bg-surface); border: 1px solid var(--sail-border); color: var(--sail-ink-strong); outline: none; text-overflow: ellipsis; }
  select:hover { background: var(--sail-bg-hover); border-color: var(--sail-border-strong); }
  select:focus-visible { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  svg { position: absolute; right: 9px; pointer-events: none; }
</style>
