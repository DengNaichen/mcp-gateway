<script lang="ts">
  import { t } from '@mcp-gateway/ui/core/i18n'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { Badge, EmptyState, FlushCard, Segmented, StatusDot } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { ArrowLink } from '@mcp-gateway/ui/views/overview'
  import type { BreakdownRow } from './aggregation'
  import { toolDrawerKind, type TopToolItem } from './telemetry'
  import type { Snapshot } from './model'
  import { ov } from './state.svelte'

  let {
    snap, liveServices,
    serviceTraffic,
  }: {
    liveServices: Set<string>
    snap: Snapshot
    serviceTraffic: BreakdownRow[]
  } = $props()

  let tab = $state(0)
  function openTool(hit: TopToolItem) {
    const tool = snap.toolByID.get(hit.id)
    ov.openDrawer(toolDrawerKind(hit, tool, liveServices), hit.id)
  }
  const maxToolHits = $derived(snap.maxTopHits)
  const maxSrvCalls = $derived(serviceTraffic[0]?.calls ?? 1)
  const pct = (hits: number, max: number) => 100 * hits / max
</script>

<FlushCard>
  <div class="head">
    <Segmented bind:value={tab} options={[t('overview.right_tab.top_tools'), t('overview.traffic.title')]} />
    {#if tab === 0}
      <ArrowLink label={t('overview.right.search_tools')} onclick={() => window.dispatchEvent(new Event('openquicksearch'))} />
    {:else}
      <ArrowLink label={t('overview.right.manage')} onclick={() => route.go('/app/services')} />
    {/if}
  </div>

  {#if tab === 0}
    {#if snap.telemetry.topTools.length === 0}
      <div class="empty"><EmptyState title={t('overview.top_tools.empty')} /></div>
    {:else}
      {#each snap.telemetry.topTools as tool, i (tool.id)}
        <button class="row" class:last={i === snap.telemetry.topTools.length - 1} type="button" onclick={() => openTool(tool)}>
          <div class="trow">
            <span class="tname mono">{tool.name || tool.id}</span>
            <span class="tsrv">{tool.serverName}</span>
            {#if tool.access === 'write'}<Badge tone="warning" label={t('overview.badge.write')} />{/if}
          </div>
          <div class="meta">
            <div class="meter"><div class="mfill" style:width="{pct(tool.hits, maxToolHits)}%"></div></div>
            <span class="hits mono">{t('overview.top_tools.hits', tool.hits)}</span>
            <span class="arrow"><Icon name="chevronRight" size={14} /></span>
          </div>
        </button>
      {/each}
    {/if}
  {:else if serviceTraffic.length === 0}
    <div class="empty"><EmptyState title={t('overview.traffic.empty')} /></div>
  {:else}
    {#each serviceTraffic as row, i (row.id)}
      <button class="row" class:last={i === serviceTraffic.length - 1} type="button" disabled={!liveServices.has(row.id)} onclick={() => ov.openDrawer('service', row.id)}>
        <div class="trow">
          <StatusDot color={row.errors > 0 ? 'danger' : 'success'} />
          <span class="sname">{row.label}</span>
          {#if row.unknown_access}<span class="tsrv">{t('overview.traffic.unknown', row.unknown_access)}</span>{/if}
          {#if row.errors > 0}
            <Badge tone="danger" label={t('overview.metric.failures', row.errors)} />
          {/if}
          {#if row.writes > 0}
            <Badge tone="warning" label={t('overview.traffic.writes', row.writes)} />
          {/if}
        </div>
        <div class="meta">
          <div class="meter"><div class="mfill" style:width="{pct(row.calls, maxSrvCalls)}%"></div></div>
          <span class="hits mono">{row.calls} {t('overview.trend.calls_unit')}</span>
          {#if liveServices.has(row.id)}<span class="arrow"><Icon name="chevronRight" size={14} /></span>{/if}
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
  .row.last { border-bottom: 0; }
  .row:disabled { cursor: default; }
  .row:enabled:hover { background: var(--sail-bg-hover); }
  .row:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .trow { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: var(--sail-space-2); }
  .tname {
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-strong);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }
  .tsrv {
    font-size: var(--sail-text-xs);
    color: var(--sail-ink-faint);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    flex-shrink: 0;
  }
  .sname {
    font-size: var(--sail-text-sm);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-strong);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .meta { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-2); }
  .meter {
    display: flex;
    width: 60px;
    height: 4px;
    border-radius: var(--sail-radius-pill);
    background: var(--sail-bg-muted);
    overflow: hidden;
  }
  .mfill { height: 100%; border-radius: var(--sail-radius-pill); background: var(--sail-ink-body); }
  .hits {
    width: 48px;
    text-align: right;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-strong);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .arrow { display: inline-flex; color: var(--sail-ink-faint); transition: color var(--sail-duration-fast) var(--sail-ease); }
  .row:hover .arrow { color: var(--sail-accent); }
</style>
