<script lang="ts">
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { Segmented } from '@mcp-gateway/ui/sail'
  import type { PulseBucket } from '@mcp-gateway/ui/views/overview'
  import '@mcp-gateway/ui/styles/sail.css'
  import type { BreakdownRow, PulseStackedBucket } from './aggregation'
  import { ov } from './state.svelte'

  let {
    buckets,
    hosts,
    services,
    hostBuckets,
    serviceBuckets,
  }: {
    buckets: PulseBucket[]
    hosts: BreakdownRow[]
    services: BreakdownRow[]
    hostBuckets: PulseStackedBucket[]
    serviceBuckets: PulseStackedBucket[]
  } = $props()

  let tab = $state(0)
  let hoveredIdx = $state(-1)
  let hoveredId = $state<string | null>(null)

  const hm = (iso: string) => {
    const d = new Date(iso)
    return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  }

  function formatPulseBucket(b: PulseBucket): string {
    const slot = `${hm(b.start)}–${hm(b.end)}`
    if (b.total === 0) return slot + t('overview.pulse.bucket_no_requests')
    if (b.error > 0) return t('overview.pulse.bucket_stats', slot, b.total, Math.max(0, b.total - b.error), b.error)
    return t('overview.pulse.bucket_all_ok', slot, b.total)
  }

  const rows = $derived(tab === 1 ? hosts : services)
  const stacked = $derived(tab === 1 ? hostBuckets : serviceBuckets)
  const totalCalls = $derived(rows.reduce((sum, r) => sum + r.calls, 0))

  const palette = ['var(--sail-accent)', '#0d9488', '#d97706', '#0284c7', 'var(--sail-ink-faint)']
  const colorMap = $derived.by(() => {
    const m = new Map<string, string>()
    rows.forEach((r, i) => m.set(r.id, palette[i % palette.length]))
    return m
  })
  const nameMap = $derived.by(() => new Map(rows.map((r) => [r.id, r.label])))
  const colorOf = (id: string) => colorMap.get(id) ?? palette[palette.length - 1]

  const stats = $derived.by(() => {
    let max = 1, peakIdx = -1, peakTotal = 0
    buckets.forEach((b, i) => {
      if (b.total > max) max = b.total
      if (b.total > 0 && b.total >= peakTotal) {
        peakIdx = i
        peakTotal = b.total
      }
    })
    return { max, peakIdx }
  })

  const activeMax = $derived.by(() => {
    const list = tab === 0 ? buckets : stacked
    let max = 1
    for (const b of list) {
      if (b.total > max) max = b.total
    }
    return max
  })

  const yMax = $derived(activeMax <= 2 ? Math.max(2, activeMax) : Math.ceil(activeMax / 2) * 2)

  const MAX_BAR_H = 128
  const MIN_BAR_H = 6

  const barH = (total: number) => {
    if (total <= 0) return 3
    return Math.max(MIN_BAR_H, Math.min(MAX_BAR_H, Math.round((total / yMax) * MAX_BAR_H)))
  }
  const errH = (b: PulseBucket, h: number) => Math.max(3, Math.min(h - 3, Math.round(h * (b.error / b.total))))

  const formatStackedBucket = (b: PulseStackedBucket): string => {
    const slot = `${hm(b.start)}–${hm(b.end)}`
    if (b.total === 0) return `${slot} 无请求`
    const top = [...b.segments]
      .sort((a, b) => b.count - a.count)
      .map((s) => `${nameMap.get(s.id) ?? s.id} ${s.count}`)
      .join(' · ')
    return `${slot} 共 ${b.total} 次（${top}）`
  }

  const readout = $derived.by(() => {
    if (tab === 0) {
      if (hoveredIdx >= 0 && hoveredIdx < buckets.length) return formatPulseBucket(buckets[hoveredIdx])
      if (stats.peakIdx >= 0) return t('overview.pulse.peak', formatPulseBucket(buckets[stats.peakIdx]))
      return t('overview.pulse.no_requests')
    }
    if (hoveredIdx >= 0 && hoveredIdx < stacked.length) return formatStackedBucket(stacked[hoveredIdx])
    return totalCalls > 0 ? `共 ${totalCalls} 次` : t('overview.pulse.no_requests')
  })

  const sharePct = (calls: number) => (totalCalls > 0 ? Math.round((calls / totalCalls) * 100) : 0)
</script>

<div class="card sail-elev-card">
  <div class="head">
    <div class="titles">
      <span class="title">{t('overview.pulse.title')}</span>
      <span class="sub">{t('overview.pulse.subtitle')}</span>
    </div>
    <div class="controls">
      <span class="readout" title={readout}>{readout}</span>
      <Segmented
        size="sm"
        value={tab}
        options={['全部', '按宿主', '按服务']}
        onchange={(i) => {
          tab = i
          hoveredIdx = -1
          hoveredId = null
        }}
      />
    </div>
  </div>

  <!-- Same 48-slot bar geometry across all 3 tabs -->
  <div class="chart">
    <div class="y-axis mono tnum" aria-hidden="true">
      <span>{yMax}</span>
      <span>{yMax / 2}</span>
      <span>0</span>
    </div>
    <div class="plot">
      <div class="bars" role="presentation" onmouseleave={() => (hoveredIdx = -1)}>
        <div class="grid" aria-hidden="true">
          <div class="grid-line"></div>
          <div class="grid-line"></div>
          <div class="grid-line base"></div>
        </div>
        {#if tab === 0}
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
        {:else}
          {#each stacked as b, i (i)}
            {@const h = barH(b.total)}
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <div class="slot" title={formatStackedBucket(b)} onmouseenter={() => (hoveredIdx = i)} role="presentation">
              {#if b.total === 0}
                <div class="zero"></div>
              {:else}
                <div class="bar stack-cat" style:height="{h}px">
                  {#each b.segments as seg (seg.id)}
                    <div
                      class="seg"
                      class:dim={hoveredId !== null && hoveredId !== seg.id}
                      style:flex="{seg.count} 1 0"
                      style:background={colorOf(seg.id)}
                    ></div>
                  {/each}
                </div>
              {/if}
            </div>
          {/each}
        {/if}
      </div>

      <div class="axis mono tnum">
        <span>{t('overview.pulse.axis_12h')}</span>
        <span>{t('overview.pulse.axis_6h')}</span>
        <span>{t('overview.pulse.axis_now')}</span>
      </div>
    </div>
  </div>

  {#if tab !== 0 && rows.length > 0}
    <div class="breakdown" role="presentation" onmouseleave={() => (hoveredId = null)}>
      {#each rows as row (row.id)}
        {@const c = colorOf(row.id)}
        {@const pct = sharePct(row.calls)}
        <button
          class="item"
          class:active={hoveredId === row.id}
          class:dim={hoveredId !== null && hoveredId !== row.id}
          type="button"
          onmouseenter={() => (hoveredId = row.id)}
          onclick={() => (tab === 2 ? ov.openDrawer('service', row.id) : route.go('/app/logs'))}
        >
          <div class="item-top">
            <div class="item-name">
              <span class="sq" style:background={c}></span>
              <span class="name" title={row.label}>{row.label}</span>
            </div>
            <span class="item-total tnum">{row.calls}<span class="unit">次</span></span>
          </div>

          <div class="item-track" aria-hidden="true">
            <div class="item-fill" style:width="{Math.max(4, pct)}%" style:background={c}></div>
          </div>

          <div class="item-meta tnum">
            <span>{pct}%</span>
            {#if row.writes > 0}
              <span>{row.writes} 写</span>
            {/if}
            {#if row.errors > 0}
              <span class="meta-err">{row.errors} 失败</span>
            {/if}
          </div>
        </button>
      {/each}
    </div>
  {/if}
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
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    gap: var(--sail-space-3);
    flex-wrap: nowrap;
  }
  .titles { display: flex; align-items: baseline; flex-shrink: 0; gap: var(--sail-space-2); }
  .title { font-size: var(--sail-text-md); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); white-space: nowrap; }
  .sub { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .controls { display: flex; align-items: center; justify-content: flex-end; flex: 1 1 0; min-width: 0; gap: var(--sail-space-3); }
  .controls > :global(:last-child) { flex-shrink: 0; }
  .readout { min-width: 0; font-family: var(--sail-font-mono); font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

  .chart { display: flex; align-items: flex-start; width: 100%; gap: var(--sail-space-2); padding-top: var(--sail-space-1); }
  .y-axis {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    align-items: flex-end;
    height: 128px;
    min-width: 20px;
    flex-shrink: 0;
    font-size: var(--sail-text-2xs);
    line-height: 1;
    color: var(--sail-ink-faint);
  }
  .plot { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-2); }
  .bars { position: relative; display: flex; align-items: flex-end; width: 100%; height: 128px; gap: 0; }
  .grid {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    pointer-events: none;
    z-index: 0;
  }
  .grid-line { width: 100%; height: 0; border-top: 1px dashed var(--sail-border); }
  .grid-line.base { border-top-style: solid; border-top-color: var(--sail-divider); }
  .slot { position: relative; z-index: 1; display: flex; flex-direction: column; justify-content: flex-end; flex: 1 1 0; min-width: 0; height: 100%; padding: 0 2px; cursor: pointer; }
  .zero { width: 100%; height: 3px; border-radius: var(--sail-radius-pill); background: var(--sail-bg-muted); transition: background-color var(--sail-duration-hover-out) var(--sail-ease); }
  .slot:hover .zero { background: var(--sail-border-strong); transition-duration: 0ms; }
  .bar { width: 100%; border-radius: 3px; overflow: hidden; transition: opacity var(--sail-duration-hover-out) var(--sail-ease); }
  .slot:hover .bar { opacity: 0.78; transition-duration: 0ms; }
  .bar.ok { background: var(--sail-success-ink); }
  .bar.err { background: var(--sail-danger-ink); }
  .bar.stack { display: flex; flex-direction: column; }
  .bar.stack .e { width: 100%; background: var(--sail-danger-ink); flex-shrink: 0; }
  .bar.stack .o { width: 100%; flex: 1 1 0; background: var(--sail-success-ink); }
  .bar.stack-cat { display: flex; flex-direction: column-reverse; gap: 1.5px; }
  .seg { width: 100%; min-height: 2px; transition: opacity var(--sail-duration-fast) var(--sail-ease); }
  .seg.dim { opacity: 0.25; }
  .axis { display: flex; justify-content: space-between; width: 100%; font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }

  .breakdown {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
    gap: var(--sail-space-2);
    width: 100%;
    padding-top: var(--sail-space-3);
    border-top: 1px solid var(--sail-divider);
  }
  .item {
    display: flex;
    flex-direction: column;
    padding: var(--sail-space-2) var(--sail-space-3);
    gap: 6px;
    border: 0;
    border-radius: var(--sail-radius-md);
    background: transparent;
    text-align: left;
    cursor: pointer;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), opacity var(--sail-duration-fast) var(--sail-ease);
  }
  .item:hover,
  .item.active { background: var(--sail-bg-hover); }
  .item.dim { opacity: 0.52; }
  .item:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .item-top { display: flex; align-items: baseline; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .item-name { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: 7px; }
  .sq { width: 8px; height: 8px; border-radius: 2.5px; flex-shrink: 0; }
  .name { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .item-total { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .item-total .unit { margin-left: 2px; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-regular); color: var(--sail-ink-muted); }
  .item-track { width: 100%; height: 3px; border-radius: var(--sail-radius-pill); background: var(--sail-bg-muted); overflow: hidden; }
  .item-fill { height: 100%; border-radius: var(--sail-radius-pill); transition: width var(--sail-duration-fast) var(--sail-ease); }
  .item-meta { display: flex; align-items: center; gap: 6px; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .item-meta span + span::before { content: '·'; margin-right: 6px; color: var(--sail-ink-faint); }
  .item-meta .meta-err { color: var(--sail-danger-ink); font-weight: var(--sail-weight-medium); }
</style>
