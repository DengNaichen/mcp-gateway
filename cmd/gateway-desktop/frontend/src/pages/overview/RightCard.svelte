<script lang="ts">
  // renderOverviewRightSwitchCard: services / top tools (activity.go).
  import { t } from '$lib/i18n'
  import { cleanDescriptionSummary } from '$lib/description'
  import { route } from '$lib/router.svelte'
  import Icon from '$lib/Icon.svelte'
  import { Badge, EmptyState, FlushCard, Segmented, StatusDot } from '$lib/sail'
  import '$lib/sail/sail.css'
  import { hasError } from '../services/readiness'
  import { requestAddService } from '../services/add/state.svelte'
  import ArrowLink from './ArrowLink.svelte'
  import { countTools, protocolLabel } from './logic'
  import type { Snapshot } from './model'
  import { ov } from './state.svelte'

  let { snap }: { snap: Snapshot } = $props()

  function addService() {
    requestAddService()
    route.go('/app/services')
  }
  const pct = (hits: number) => Math.max(8, Math.min(100, Math.round((hits / snap.maxTopHits) * 100)))
</script>

<FlushCard>
  <div class="head">
    <Segmented bind:value={ov.rightTab} options={[t('overview.right_tab.services'), t('overview.right_tab.top_tools')]} />
    {#if ov.rightTab === 0}
      <ArrowLink label={t('overview.right.manage')} onclick={() => route.go('/app/services')} />
    {:else}
      <ArrowLink label={t('overview.right.search_tools')} onclick={() => window.dispatchEvent(new Event('openquicksearch'))} />
    {/if}
  </div>

  {#if ov.rightTab === 0}
    {#if snap.realServers.length === 0}
      <div class="empty"><EmptyState title={t('overview.services.empty')} actionLabel={t('overview.action.add_service')} onaction={addService} /></div>
    {:else}
      {#each snap.realServers as row, i (row.server.id)}
        {@const s = row.server}
        {@const r = row.readiness}
        {@const c = countTools(row.tools)}
        <button class="row" class:last={i === snap.realServers.length - 1} type="button" onclick={() => ov.openDrawer('service', s.id)}>
          <div class="main">
            <div class="top">
              <StatusDot color={r.dotColor} />
              <span class="sname">{s.name}</span>
              {#if r.badgeLabel}
                <Badge tone={r.badgeTone} label={r.badgeLabel} />
              {:else if !s.enabled}
                <span class="off">{t('common.disabled')}</span>
              {/if}
              {#if s.enabled && c.openWrite > 0}<Badge tone="warning" label={t('common.write_badge', c.openWrite)} />{/if}
            </div>
            {#if r.rowSummary}
              <span class="sum" class:danger={hasError(r)}>{cleanDescriptionSummary(r.rowSummary)}</span>
            {:else}
              <span class="sum">{t('overview.services.protocol_tools', protocolLabel(s), c.open, c.total)}</span>
            {/if}
          </div>
          <span class="arrow"><Icon name="chevronRight" size={15} /></span>
        </button>
      {/each}
    {/if}
  {:else if snap.telemetry.topTools.length === 0}
    <div class="empty"><EmptyState title={t('overview.top_tools.empty')} /></div>
  {:else}
    {#each snap.telemetry.topTools as tool, i (tool.id)}
      <button class="row tight" class:last={i === snap.telemetry.topTools.length - 1} type="button" onclick={() => ov.openDrawer('tool', tool.id)}>
        <div class="trow">
          <span class="tname mono">{tool.name}</span>
          <span class="tsrv">{tool.serverName}</span>
          {#if !tool.readOnly}<Badge tone="warning" label={t('overview.badge.write')} />{/if}
        </div>
        <div class="tmeta">
          <div class="meter"><div class="mfill" style:width="{pct(tool.hits)}%"></div></div>
          <span class="hits mono">{t('overview.top_tools.hits', tool.hits)}</span>
          <span class="arrow"><Icon name="chevronRight" size={14} /></span>
        </div>
      </button>
    {/each}
  {/if}
</FlushCard>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 12px 20px; gap: 10px; border-bottom: 1px solid var(--sail-divider); box-sizing: border-box; }
  .empty { width: 100%; padding: 18px 20px; box-sizing: border-box; }
  .row { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 13px 20px; gap: 12px; border: 0; border-bottom: 1px solid var(--sail-divider); background: transparent; text-align: left; cursor: pointer; }
  .row.tight { padding: 12px 20px; }
  .row.last { border-bottom: 0; }
  .row:hover { background: var(--sail-bg-hover); }
  .main { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 4px; }
  .top { display: flex; align-items: center; width: 100%; gap: 8px; min-width: 0; }
  .sname { font-size: 13.5px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .off { font-size: 11.5px; color: var(--sail-ink-faint); white-space: nowrap; }
  .sum { font-size: 12px; color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .sum.danger { color: var(--sail-danger-ink); }
  .arrow { display: inline-flex; flex-shrink: 0; color: var(--sail-ink-faint); }
  .row:hover .arrow { color: var(--sail-accent); }
  .trow { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: 8px; }
  .tname { font-size: 13px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; }
  .tsrv { font-size: 12px; color: var(--sail-ink-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tmeta { display: flex; align-items: center; flex-shrink: 0; gap: 10px; }
  .meter { display: flex; width: 54px; height: 5px; border-radius: 999px; background: var(--sail-bg-muted); overflow: hidden; }
  .mfill { height: 100%; border-radius: 999px; background: var(--sail-ink-body); }
  .hits { width: 40px; text-align: right; font-size: 12px; font-weight: 600; color: var(--sail-ink-strong); font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
