<script lang="ts">
  // sailKPICard (catalog/kpi.go).
  import { StatusDot, colorsForTone, type BadgeTone } from '$lib/sail'
  import '$lib/sail/sail.css'

  let { label, value, hint = '', tone = 'neutral', onclick }: { label: string; value: string; hint?: string; tone?: BadgeTone; onclick?: () => void } = $props()
</script>

<button class="kpi sail-elev-card" type="button" {onclick}>
  <div class="top">
    <span class="label">{label}</span>
    {#if tone === 'warning' || tone === 'danger'}<StatusDot color={colorsForTone(tone).ink} />{/if}
  </div>
  <span class="value">{value}</span>
  {#if hint}<span class="hint">{hint}</span>{/if}
</button>

<style>
  .kpi { display: flex; flex-direction: column; align-items: stretch; flex: 1 1 0; min-width: 176px; padding: 18px 20px; gap: 6px; border-radius: 10px; background: var(--sail-bg-surface); text-align: left; cursor: pointer; }
  .kpi:hover { background: var(--sail-bg-hover); border-color: var(--sail-border-strong); }
  .top { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .label { font-size: 12px; font-weight: 500; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .value { font-size: 24px; font-weight: 700; color: var(--sail-ink-strong); font-feature-settings: 'tnum'; }
  .hint { font-size: 11.5px; color: var(--sail-ink-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
