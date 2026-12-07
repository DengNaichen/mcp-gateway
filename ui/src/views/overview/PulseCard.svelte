<script lang="ts">
  // renderOverviewPulseCard: 48 x 15-minute buckets (metrics.go).
  import { t } from '../../core/i18n.js'
  import type { PulseBucket } from './model.js'
  import '../../styles/sail.css'
  /** ovFormatPulseBucket. */
  function formatPulseBucket(b: PulseBucket): string {
    const hm = (iso: string) => { const d = new Date(iso); return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}` }
    const slot = `${hm(b.start)}–${hm(b.end)}`
    if (b.total === 0) return slot + t('overview.pulse.bucket_no_requests')
    if (b.error > 0) return t('overview.pulse.bucket_stats', slot, b.total, Math.max(0, b.total - b.error), b.error)
    return t('overview.pulse.bucket_all_ok', slot, b.total)
  }

  let { buckets }: { buckets: PulseBucket[] } = $props()

  // Local hover index only drives the top readout; bar highlights are pure CSS.
  let hoveredIdx = $state(-1)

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
    const h = hoveredIdx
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
  const errH = (b: PulseBucket, h: number) => Math.max(3, Math.min(h - 3, Math.round(h * (b.error / b.total))))
</script>

<div class="card sail-elev-card">
  <div class="head">
    <div class="titles">
      <span class="title">{t('overview.pulse.title')}</span>
      <span class="sub">{t('overview.pulse.subtitle')}</span>
    </div>
    <span class="readout">{readout}</span>
  </div>

  <div class="bars" role="presentation" onmouseleave={() => (hoveredIdx = -1)}>
    {#each buckets as b, i (i)}
      {@const h = barH(b.total)}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="slot" title={formatPulseBucket(b)} onmouseenter={() => (hoveredIdx = i)} role="presentation">
        {#if b.total === 0}
          <div class="zero"></div>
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

  <div class="axis mono tnum">
    <span>{t('overview.pulse.axis_12h')}</span>
    <span>{t('overview.pulse.axis_6h')}</span>
    <span>{t('overview.pulse.axis_now')}</span>
  </div>
</div>

<style>
  .card {
    display: flex;
    flex-direction: column;
    width: 100%;
    padding: var(--sail-space-4) var(--sail-space-5);
    gap: var(--sail-space-3);
    border-radius: var(--sail-radius-lg);
    background: var(--sail-bg-surface);
  }
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-3); }
  .titles { display: flex; align-items: baseline; gap: var(--sail-space-2); }
  .title { font-size: var(--sail-text-md); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); white-space: nowrap; }
  .sub { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .readout { font-family: var(--sail-font-mono); font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .bars { display: flex; align-items: flex-end; width: 100%; height: 48px; padding-top: var(--sail-space-1); gap: 0; }
  .slot { display: flex; flex-direction: column; justify-content: flex-end; flex: 1 1 0; min-width: 0; height: 100%; padding: 0 2px; cursor: pointer; }
  .zero { width: 100%; height: 3px; border-radius: var(--sail-radius-pill); background: var(--sail-bg-muted); transition: background-color var(--sail-duration-hover-out) var(--sail-ease); }
  .slot:hover .zero { background: var(--sail-border-strong); transition-duration: 0ms; }
  .bar { width: 100%; border-radius: var(--sail-radius-xs); transition: opacity var(--sail-duration-hover-out) var(--sail-ease); }
  .slot:hover .bar { opacity: 0.85; transition-duration: 0ms; }
  .bar.ok { background: var(--sail-success-ink); }
  .bar.err { background: var(--sail-danger-ink); }
  .bar.stack { display: flex; flex-direction: column; overflow: hidden; }
  .e { width: 100%; background: var(--sail-danger-ink); }
  .o { width: 100%; flex: 1 1 0; background: var(--sail-success-ink); }
  .axis { display: flex; justify-content: space-between; width: 100%; font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
</style>
