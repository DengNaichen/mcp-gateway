<script lang="ts">
  // renderOverviewPulseCard: 48 x 15-minute buckets (metrics.go).
  import { t } from '$lib/i18n'
  import type { Schemas } from '$lib/mock/types'
  import '$lib/sail/sail.css'
  import { formatPulseBucket } from './logic'
  import { ov } from './state.svelte'

  let { buckets }: { buckets: Schemas['PulseBucket'][] } = $props()

  // ovPulseStats: max bucket, peak index (last bucket on ties) and the readout line.
  const stats = $derived.by(() => {
    let max = 1, peakIdx = -1, peakTotal = 0
    buckets.forEach((b, i) => {
      if (b.total > max) max = b.total
      if (b.total > 0 && b.total >= peakTotal) { peakIdx = i; peakTotal = b.total }
    })
    return { max, peakIdx }
  })
  const readout = $derived.by(() => {
    const h = ov.hoveredPulseIdx
    if (h >= 0 && h < buckets.length) return formatPulseBucket(buckets[h])
    if (stats.peakIdx >= 0) return t('overview.pulse.peak', formatPulseBucket(buckets[stats.peakIdx]))
    return t('overview.pulse.no_requests')
  })

  const barH = (total: number) => {
    if (total <= 0) return 3
    if (stats.max <= 1) return 42
    const ratio = Math.sqrt(total) / Math.sqrt(stats.max)
    return Math.max(6, Math.min(42, Math.round(6 + ratio * 36)))
  }
  const errH = (b: Schemas['PulseBucket'], h: number) => Math.max(3, Math.min(h - 3, Math.round(h * (b.error / b.total))))
</script>

<div class="card sail-elev-card">
  <div class="head">
    <div class="titles">
      <span class="title">{t('overview.pulse.title')}</span>
      <span class="sub">{t('overview.pulse.subtitle')}</span>
    </div>
    <span class="readout">{readout}</span>
  </div>

  <div class="bars" role="presentation" onmouseleave={() => (ov.hoveredPulseIdx = -1)}>
    {#each buckets as b, i (i)}
      {@const h = barH(b.total)}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="slot" title={formatPulseBucket(b)} onmouseenter={() => (ov.hoveredPulseIdx = i)} role="presentation">
        {#if b.total === 0}
          <div class="zero" class:hot={ov.hoveredPulseIdx === i}></div>
        {:else if b.error === 0}
          <div class="bar ok" style:height="{h}px"></div>
        {:else if b.total - b.error <= 0}
          <div class="bar err" style:height="{h}px"></div>
        {:else}
          <div class="bar stack" style:height="{h}px">
            <div class="e" style:height="{errH(b, h)}px"></div>
            <div class="o"></div>
          </div>
        {/if}
      </div>
    {/each}
  </div>

  <div class="axis">
    <span>{t('overview.pulse.axis_12h')}</span>
    <span>{t('overview.pulse.axis_6h')}</span>
    <span>{t('overview.pulse.axis_now')}</span>
  </div>
</div>

<style>
  .card { display: flex; flex-direction: column; width: 100%; padding: 14px 20px; gap: 10px; border-radius: 10px; background: var(--sail-bg-surface); }
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 12px; }
  .titles { display: flex; align-items: baseline; gap: 8px; }
  .title { font-size: 13.5px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; }
  .sub { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .readout { font-family: "SF Mono", ui-monospace, Menlo, monospace; font-size: 11.5px; color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .bars { display: flex; align-items: flex-end; width: 100%; height: 46px; padding-top: 4px; gap: 3px; box-sizing: border-box; }
  .slot { display: flex; flex-direction: column; justify-content: flex-end; flex: 1 1 0; min-width: 0; height: 100%; cursor: pointer; }
  .zero { width: 100%; height: 3px; border-radius: 1.5px; background: var(--sail-bg-muted); }
  .zero.hot { background: var(--sail-border-strong); }
  .bar { width: 100%; border-radius: 2.5px 2.5px 1.5px 1.5px; }
  .bar.ok { background: var(--sail-success-ink); }
  .bar.err { background: var(--sail-danger-ink); }
  .bar.stack { display: flex; flex-direction: column; overflow: hidden; }
  .e { width: 100%; background: var(--sail-danger-ink); }
  .o { width: 100%; flex: 1 1 0; background: var(--sail-success-ink); }
  .axis { display: flex; justify-content: space-between; width: 100%; font-family: "SF Mono", ui-monospace, Menlo, monospace; font-size: 11px; color: var(--sail-ink-faint); }
</style>
