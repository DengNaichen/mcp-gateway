<script lang="ts">
  // renderOverviewRecentLogsCard (activity.go).
  import { t } from '$lib/i18n'
  import { route } from '$lib/router.svelte'
  import Icon from '$lib/Icon.svelte'
  import type { Event, Tool } from '$data/types'
  import { EmptyState, FlushCard, ListCardHeader, StatusDot } from '$lib/sail'
  import '$lib/sail/sail.css'
  import { formatTime, parseEventDetail, statusDotColor } from '../logs/parse'
  import ArrowLink from './ArrowLink.svelte'
  import { logSummary } from './logic'
  import { ov } from './state.svelte'

  let { events, toolByID }: { events: Event[]; toolByID: Map<string, Tool> } = $props()
  const shown = $derived(events.slice(0, 7))
</script>

<FlushCard>
  <ListCardHeader title={t('overview.recent.title')}>
    {#snippet right()}<ArrowLink label={t('overview.recent.all_logs')} onclick={() => route.go('/app/logs')} />{/snippet}
  </ListCardHeader>

  {#if events.length === 0}
    <div class="empty"><EmptyState title={t('overview.recent.empty')} /></div>
  {:else}
    {#each shown as ev, i (ev.id)}
      {@const title = ev.title.trim() || ev.id}
      <button class="row" class:last={i === shown.length - 1} type="button" onclick={() => ov.openDrawer('log', ev.id)}>
        <div class="main">
          <div class="top">
            <StatusDot color={statusDotColor(ev.status)} />
            <span class="name" class:mono={ev.kind !== 'discover'}>{title}</span>
          </div>
          <span class="sum">{logSummary(ev, parseEventDetail(ev, toolByID))}</span>
        </div>
        <div class="meta">
          <span class="dur mono">{ev.duration_ms} ms</span>
          <span class="time">{formatTime(ev.time)}</span>
          <span class="arrow"><Icon name="chevronRight" size={14} /></span>
        </div>
      </button>
    {/each}
  {/if}
</FlushCard>

<style>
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
  .sum { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .meta { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-3); }
  .dur { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .time { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .arrow { display: inline-flex; color: var(--sail-ink-faint); transition: color var(--sail-duration-fast) var(--sail-ease); }
  .row:hover .arrow { color: var(--sail-accent); }
</style>
