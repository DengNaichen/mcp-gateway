<script lang="ts">
  // renderOverviewRightSwitchCard: services / top tools (activity.go).
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { cleanDescriptionSummary } from '@mcp-gateway/ui/core/description'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { Badge, EmptyState, FlushCard, Segmented, StatusDot } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { hasError } from '../services/readiness'
  import { requestAddService } from '../services/add/state.svelte'
  import { ArrowLink } from '@mcp-gateway/ui/views/overview'
  import { countTools, transportLabel } from './logic'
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
              <span class="sum" class:danger={hasError(r)}><span class="part">{cleanDescriptionSummary(r.rowSummary)}</span></span>
            {:else}
              <span class="sum">
                <span class="part">{transportLabel(s)}</span>
                <span class="sep" aria-hidden="true"></span>
                <span class="part">{t('overview.services.tools_count', c.open, c.total)}</span>
              </span>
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
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    min-height: 52px;
    padding: var(--sail-space-2) var(--sail-space-5);
    gap: var(--sail-space-3);
    border-bottom: 1px solid var(--sail-divider);
  }
  .empty { width: 100%; padding: var(--sail-space-5); }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-5);
    gap: var(--sail-space-3);
    border: 0;
    border-bottom: 1px solid var(--sail-divider);
    background: transparent;
    text-align: left;
    cursor: pointer;
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .row.tight { padding: var(--sail-space-3) var(--sail-space-5); }
  .row.last { border-bottom: 0; }
  .row:hover { background: var(--sail-bg-hover); }
  .row:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .main { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1); }
  .top { display: flex; align-items: center; width: 100%; min-height: 22px; gap: var(--sail-space-2); min-width: 0; }
  .sname { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .off { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; }
  .sum { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; }
  .part { white-space: nowrap; flex-shrink: 0; }
  .part:last-child { flex-shrink: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .sep { width: 1px; height: 10px; background: var(--sail-border); flex-shrink: 0; }
  .sum.danger { color: var(--sail-danger-ink); }
  .arrow { display: inline-flex; flex-shrink: 0; color: var(--sail-ink-faint); transition: color var(--sail-duration-fast) var(--sail-ease); }
  .row:hover .arrow { color: var(--sail-accent); }
  .trow { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: var(--sail-space-2); }
  .tname { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .tsrv { font-size: var(--sail-text-xs); color: var(--sail-ink-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; flex-shrink: 0; }
  .tmeta { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-2); }
  .meter { display: flex; width: 52px; height: 4px; border-radius: var(--sail-radius-pill); background: var(--sail-bg-muted); overflow: hidden; }
  .mfill { height: 100%; border-radius: var(--sail-radius-pill); background: var(--sail-ink-body); }
  .hits { width: 40px; text-align: right; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
