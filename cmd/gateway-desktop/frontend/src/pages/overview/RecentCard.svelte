<script lang="ts">
  // renderOverviewRecentLogsCard (activity.go).
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import type { Event, Tool } from '$data/types'
  import { EmptyState, FlushCard, Segmented, StatusDot } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { parseEventDetail } from '../logs/parse'
  import { formatTime, rowDotColor } from '@mcp-gateway/ui/views/logs'
  import { ArrowLink } from '@mcp-gateway/ui/views/overview'
  import { formatRecentTime, logSummaryParts } from './logic'
  import { ov } from './state.svelte'

  let { events, toolByID, now }: { events: Event[]; toolByID: Map<string, Tool>; now: number } = $props()
  const filtered = $derived(
    ov.recentTab === 0
      ? events.filter((ev) => ev.kind === 'invoke' || ev.kind === 'agent_tool')
      : ov.recentTab === 1
        ? events.filter((ev) => ev.kind === 'discover')
        : events,
  )
  const shown = $derived(filtered.slice(0, 7))
</script>

<FlushCard>
  <div class="head">
    <Segmented
      bind:value={ov.recentTab}
      options={[t('overview.recent_tab.calls'), t('overview.recent_tab.discover'), t('overview.recent_tab.all')]}
    />
    <ArrowLink label={t('overview.recent.all_logs')} onclick={() => route.go('/app/logs')} />
  </div>

  {#if events.length === 0}
    <div class="empty"><EmptyState title={t('overview.recent.empty')} /></div>
  {:else if shown.length === 0}
    <div class="empty"><EmptyState title={t('overview.recent_tab.empty_filtered')} /></div>
  {:else}
    {#each shown as ev, i (ev.id)}
      {@const title = ev.title.trim() || ev.id}
      {@const parts = logSummaryParts(ev, parseEventDetail(ev, toolByID))}
      <button class="row" class:last={i === shown.length - 1} type="button" onclick={() => ov.openDrawer('log', ev.id)}>
        <div class="main">
          <div class="top">
            <StatusDot color={rowDotColor(ev)} />
            <span class="name" class:mono={ev.kind !== 'discover'}>{title}</span>
          </div>
          <span class="sum">
            {#each parts as part, j (j)}
              {#if j > 0}<span class="sep" aria-hidden="true"></span>{/if}
              <span class="part">{part}</span>
            {/each}
          </span>
        </div>
        <div class="meta">
          <span class="dur mono">{ev.duration_ms} ms</span>
          <span class="time" title={formatTime(ev.time)}>{formatRecentTime(ev.time, now)}</span>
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
  .row.last { border-bottom: 0; }
  .row:hover { background: var(--sail-bg-hover); }
  .row:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .main { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1); }
  .top { display: flex; align-items: center; width: 100%; min-height: 22px; gap: var(--sail-space-2); }
  .name { flex: 1 1 0; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .name.mono { font-size: var(--sail-text-xs); }
  .sum { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .part { white-space: nowrap; flex-shrink: 0; }
  .part:last-child { flex-shrink: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .sep { width: 1px; height: 10px; background: var(--sail-border); flex-shrink: 0; }
  .meta { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-3); }
  .dur { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .time { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .arrow { display: inline-flex; color: var(--sail-ink-faint); transition: color var(--sail-duration-fast) var(--sail-ease); }
  .row:hover .arrow { color: var(--sail-accent); }
</style>
