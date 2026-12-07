<script lang="ts">
  import { t } from '../../core/i18n.js'
  import { SLOW_GATEWAY, fmtMs, gatewayOwn, makeScale, opColor, splitBar, traceRows, type Row, type WaterfallSpan } from './waterfall.js'

  let { start, end, spans, selected, onselect }: {
    start: number; end: number; spans: WaterfallSpan[]; selected: string; onselect: (spanId: string) => void
  } = $props()
  const rows = $derived(traceRows(spans))
  const sc = $derived(makeScale(start, end, rows))

  function geom(row: Row) {
    const left = sc.x(row.start)
    return { left, width: Math.max(sc.x(row.end) - left, 0.4) }
  }

  function barColor(span: WaterfallSpan) {
    if (span.failed) return 'var(--sail-danger-ink)'
    if (span.warning) return 'var(--sail-warning-ink)'
    return opColor(span.kind)
  }
</script>

<div class="wf">
  <div class="ruler">
    <span class="steps">{t('ops.trace-steps-column')}</span>
    <div class="scale">
      <span>0</span>
      <span class="tnum">{t('ops.trace-gateway-total', fmtMs(sc.shown))}</span>
    </div>
    <span class="dcol"></span>
  </div>
  {#each rows as row (row.span.id)}
    {@const span = row.span}
    {@const g = geom(row)}
    {@const sp = splitBar(span)}
    {@const res = span.result}
    {@const own = gatewayOwn(span)}
    <button type="button" class="line" class:sel={selected === span.id} onclick={() => onselect(span.id)}>
      <div class="label">
        <div class="gutter">
          {#if row.batch === 'first'}
            <span class="sp"></span><span class="arm first"></span>
          {:else if row.batch === 'middle'}
            <span class="arm mid"></span>
          {:else if row.batch === 'last'}
            <span class="arm last"></span><span class="sp"></span>
          {/if}
        </div>
        <span class="pick">
          <span class="verb">{span.label}</span>
          {#if res.tone === 'danger' || res.tone === 'warning'}
            <span class="desc" class:danger={res.tone === 'danger'} class:warning={res.tone === 'warning'} title={res.text}>{res.text}</span>
          {:else}
            <span class="desc" class:mono={span.kind !== 'discover'} title={span.title}>{span.title}</span>
          {/if}
          {#if span.upstream && own >= SLOW_GATEWAY}<span class="own">{t('ops.trace-gateway-own', fmtMs(own))}</span>{/if}
          {#if row.after > 0}<span class="after" title={t('ops.trace-gap-before')}>+{fmtMs(row.after)}</span>{/if}
        </span>
      </div>
      <div class="track">
        <div class="bar" class:split={sp !== null} style:left="{g.left}%" style:width="{g.width}%" style:background={sp ? sp.base : barColor(span)}>
          {#if sp}<span class="solid" style:left="{sp.offset}%" style:width="{sp.span}%" style:background={sp.solid}></span>{/if}
        </div>
      </div>
      <span class="dur tnum">{fmtMs(row.end - row.start)}</span>
    </button>
  {/each}
</div>

<style>
  .wf { display: flex; flex-direction: column; width: 100%; border-radius: var(--sail-radius-md); border: 1px solid var(--sail-divider); overflow: hidden; }
  .ruler { display: flex; align-items: center; width: 100%; height: 28px; background: var(--sail-bg-subtle); }
  .steps { width: 46%; flex-shrink: 0; padding: 0 var(--sail-space-3); font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-faint); white-space: nowrap; }
  .scale { display: flex; flex: 1 1 0; min-width: 0; justify-content: space-between; padding: 0 var(--sail-space-2); font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; }
  .dcol { width: 64px; flex-shrink: 0; }
  .tnum { font-variant-numeric: tabular-nums; }
  .line {
    display: flex;
    align-items: center;
    width: 100%;
    height: 32px;
    padding: 0;
    border: 0;
    border-top: 1px solid var(--sail-divider);
    background: transparent;
    text-align: left;
    cursor: pointer;
    contain: layout style paint;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .line:hover:not(.sel) { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .line.sel { background: var(--sail-bg-hover); box-shadow: inset 2px 0 0 var(--sail-accent); }
  .line:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .label { display: flex; align-items: center; width: 46%; flex-shrink: 0; height: 32px; padding: 0 var(--sail-space-3) 0 2px; }
  .gutter { display: flex; flex-direction: column; width: 16px; flex-shrink: 0; height: 100%; padding-left: 6px; }
  .sp { flex: 1 1 0; }
  .arm { width: 7px; flex: 1 1 0; border-color: var(--sail-accent-border); border-style: solid; border-width: 0; }
  .arm.first { border-width: 2px 0 0 2px; border-top-left-radius: var(--sail-radius-xs); }
  .arm.mid { border-left-width: 2px; }
  .arm.last { border-width: 0 0 2px 2px; border-bottom-left-radius: var(--sail-radius-xs); }
  .pick { display: flex; align-items: center; flex: 1 1 0; min-width: 0; height: 32px; gap: var(--sail-space-1_5); padding: 0; text-align: left; }
  .verb { flex-shrink: 0; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; }
  .desc { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .desc.mono { font-size: var(--sail-text-2xs); }
  .desc.danger { color: var(--sail-danger-ink); }
  .desc.warning { color: var(--sail-warning-ink); }
  .own { flex-shrink: 0; font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-warning-ink); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .after { flex-shrink: 0; font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .track { position: relative; flex: 1 1 0; min-width: 0; height: 12px; margin: 0 var(--sail-space-2); }
  .bar { position: absolute; top: 0; height: 100%; min-width: 4px; border-radius: var(--sail-radius-xs); }
  .bar.split { overflow: hidden; }
  .solid { position: absolute; top: 0; height: 100%; }
  .dur { width: 64px; flex-shrink: 0; padding: 0 var(--sail-space-3) 0 0; text-align: right; font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); white-space: nowrap; }
</style>
