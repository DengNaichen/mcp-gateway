<script lang="ts">
  // renderOverviewKPIGrid: 4-column runtime signal cards (metrics.go).
  import { t } from '../../core/i18n.js'
  import { Badge } from '../../sail/index.js'
  import '../../styles/sail.css'
  import type { OverviewMetrics, ServiceCounts } from './model.js'

  let { telemetry: tel, services, serviceCount, maxTools }: {
    telemetry: OverviewMetrics; services: ServiceCounts; serviceCount: number; maxTools: number
  } = $props()

  const rateStr = $derived(tel.successRatePct === null ? '—' : `${tel.successRatePct.toFixed(1)}%`)
  const unmatched = $derived(tel.noMatchCount + tel.needsContextCount)
  const rateHint = $derived(
    tel.sampleSize === 0 ? t('overview.metric.no_requests')
      : tel.errorCount > 0 ? t('overview.metric.rate_errors', tel.errorCount, unmatched)
      : unmatched > 0 ? t('overview.metric.rate_unmatched', unmatched)
      : t('overview.metric.rate_clean'),
  )
  const reqHint = $derived(
    t('overview.metric.requests_hint', tel.discoverCount, tel.invokeCount) +
      (tel.agentCount > 0 ? t('overview.metric.requests_hint_agent', tel.agentCount) : ''),
  )
  const compStr = $derived(tel.compressionPct === null ? '—' : `~${Math.round(tel.compressionPct)}%`)
  const keptPct = $derived(tel.compressionPct === null ? 0 : Math.max(4, Math.min(100, Math.round(100 - tel.compressionPct))))
  const svcHint = $derived(
    t('overview.metric.tools_available', services.enabledRealToolCount, services.realToolCount) +
      (services.errServerCount > 0 ? t('overview.metric.tools_need_fix', services.errServerCount)
        : services.pendingServerCount > 0 ? t('overview.metric.tools_pending', services.pendingServerCount) : ''),
  )
</script>

<div class="kpi-wrap">
  <div class="grid">
    <div class="card sail-elev-card">
      <div class="lrow"><span class="label" title={t('overview.metric.requests')}>{t('overview.metric.requests')}</span></div>
      <span class="value tnum">{tel.sampleSize}</span>
      <span class="hint tnum" title={reqHint}>{reqHint}</span>
    </div>

    <div class="card sail-elev-card">
      <div class="lrow">
        <span class="label" title={t('overview.metric.success_rate')}>{t('overview.metric.success_rate')}</span>
        {#if tel.errorCount > 0}<span class="badge-slot"><Badge tone="danger" label={t('overview.metric.failures', tel.errorCount)} /></span>{/if}
      </div>
      <span class="value tnum">{rateStr}</span>
      <span class="hint tnum" title={rateHint}>{rateHint}</span>
    </div>

    <div class="card sail-elev-card">
      <div class="lrow"><span class="label" title={t('overview.metric.context_savings')}>{t('overview.metric.context_savings')}</span></div>
      <span class="value tnum">{compStr}</span>
      {#if tel.avgEligible === null || tel.avgSelectedOnHit === null}
        <span class="hint tnum">{t('overview.metric.max_tools', maxTools)}</span>
      {:else}
        <div class="col">
          <span class="hint tnum">{t('overview.metric.avg_candidates', Math.round(tel.avgEligible), tel.avgSelectedOnHit)}</span>
          <div class="bar" title={t('overview.metric.candidates_tooltip', Math.round(tel.avgEligible), keptPct)}>
            <div class="fill" style:width="{keptPct}%"></div>
          </div>
        </div>
      {/if}
    </div>

    <div class="card sail-elev-card">
      <div class="lrow">
        <span class="label" title={t('overview.metric.services')}>{t('overview.metric.services')}</span>
        {#if services.errServerCount > 0}
          <span class="badge-slot"><Badge tone="danger" label={t('overview.metric.services_errors', services.errServerCount)} /></span>
        {:else if services.pendingServerCount > 0}
          <span class="badge-slot"><Badge tone="warning" label={t('overview.metric.services_pending', services.pendingServerCount)} /></span>
        {/if}
      </div>
      <div class="base">
        <span class="value tnum">{services.readyServerCount}</span>
        <span class="of tnum">{t('overview.metric.services_ready', serviceCount)}</span>
      </div>
      <span class="hint tnum" title={svcHint}>{svcHint}</span>
    </div>
  </div>
</div>

<style>
  .kpi-wrap { container-type: inline-size; width: 100%; }
  .grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--sail-space-4); width: 100%; }
  @container (max-width: 960px) {
    .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  }
  .card {
    display: flex;
    flex-direction: column;
    min-width: 0;
    padding: var(--sail-space-4) var(--sail-space-5);
    gap: var(--sail-space-2);
    border-radius: var(--sail-radius-lg);
    background: var(--sail-bg-surface);
  }
  .label {
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-muted);
    white-space: nowrap;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .badge-slot { flex-shrink: 0; display: inline-flex; }
  .value {
    font-family: var(--sail-font-display);
    font-size: var(--sail-text-2xl);
    font-weight: var(--sail-weight-semibold);
    letter-spacing: var(--sail-tracking-display);
    line-height: 1.2;
    color: var(--sail-ink-strong);
    white-space: nowrap;
  }
  .hint { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .lrow { display: flex; align-items: center; justify-content: space-between; width: 100%; min-width: 0; min-height: 22px; gap: var(--sail-space-1_5); }
  .col { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-1_5); }
  .bar { display: flex; width: 100%; height: 4px; border-radius: var(--sail-radius-pill); background: var(--sail-bg-muted); overflow: hidden; }
  .fill { height: 100%; border-radius: var(--sail-radius-pill); background: var(--sail-accent); }
  .base { display: flex; align-items: baseline; width: 100%; gap: var(--sail-space-1_5); }
  .of { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); white-space: nowrap; }
</style>
