<script lang="ts">
  // renderOverviewKPIGrid: 4-column runtime signal cards (metrics.go).
  import { t } from '$lib/i18n'
  import { Badge } from '$lib/sail'
  import '$lib/sail/sail.css'
  import type { Snapshot } from './model'

  let { snap, maxTools }: { snap: Snapshot; maxTools: number } = $props()
  const tel = $derived(snap.telemetry)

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
    t('overview.metric.tools_available', snap.enabledRealToolCount, snap.realToolCount) +
      (snap.errServerCount > 0 ? t('overview.metric.tools_need_fix', snap.errServerCount)
        : snap.pendingServerCount > 0 ? t('overview.metric.tools_pending', snap.pendingServerCount) : ''),
  )
</script>

<div class="grid">
  <div class="card sail-elev-card">
    <span class="label">{t('overview.metric.requests')}</span>
    <span class="value">{tel.sampleSize}</span>
    <span class="hint">{reqHint}</span>
  </div>

  <div class="card sail-elev-card">
    <div class="lrow">
      <span class="label">{t('overview.metric.success_rate')}</span>
      {#if tel.errorCount > 0}<Badge tone="danger" label={t('overview.metric.failures', tel.errorCount)} />{/if}
    </div>
    <span class="value">{rateStr}</span>
    <span class="hint">{rateHint}</span>
  </div>

  <div class="card sail-elev-card">
    <span class="label">{t('overview.metric.context_savings')}</span>
    <span class="value">{compStr}</span>
    {#if tel.avgEligible === null || tel.avgSelectedOnHit === null}
      <span class="hint">{t('overview.metric.max_tools', maxTools)}</span>
    {:else}
      <div class="col">
        <span class="hint">{t('overview.metric.avg_candidates', Math.round(tel.avgEligible), tel.avgSelectedOnHit)}</span>
        <div class="bar" title={t('overview.metric.candidates_tooltip', Math.round(tel.avgEligible), keptPct)}>
          <div class="fill" style:width="{keptPct}%"></div>
        </div>
      </div>
    {/if}
  </div>

  <div class="card sail-elev-card">
    <div class="lrow">
      <span class="label">{t('overview.metric.services')}</span>
      {#if snap.errServerCount > 0}
        <Badge tone="danger" label={t('overview.metric.services_errors', snap.errServerCount)} />
      {:else if snap.pendingServerCount > 0}
        <Badge tone="warning" label={t('overview.metric.services_pending', snap.pendingServerCount)} />
      {/if}
    </div>
    <div class="base">
      <span class="value">{snap.readyServerCount}</span>
      <span class="of">{t('overview.metric.services_ready', snap.realServers.length)}</span>
    </div>
    <span class="hint">{svcHint}</span>
  </div>
</div>

<style>
  .grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px; width: 100%; }
  .card { display: flex; flex-direction: column; min-width: 0; padding: 18px 20px; gap: 8px; border-radius: 10px; background: var(--sail-bg-surface); }
  .label { font-size: 12px; font-weight: 500; color: var(--sail-ink-muted); white-space: nowrap; }
  .value { font-size: 24px; font-weight: 700; color: var(--sail-ink-strong); font-variant-numeric: tabular-nums; white-space: nowrap; line-height: 1.3; }
  .hint { font-size: 12px; color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .lrow { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 6px; }
  .col { display: flex; flex-direction: column; width: 100%; gap: 6px; }
  .bar { display: flex; width: 100%; height: 4px; border-radius: 999px; background: var(--sail-bg-muted); overflow: hidden; }
  .fill { height: 100%; border-radius: 999px; background: var(--sail-accent); }
  .base { display: flex; align-items: baseline; width: 100%; gap: 5px; }
  .of { font-size: 13px; font-weight: 500; color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
