<script lang="ts">

  import { untrack } from 'svelte'
  import type { PageProps } from '../index'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { scenario } from '$data/scenario.svelte'
  import { events as eventsOf, tracePage } from '$data/events'
  import { AlertBox, Badge, Button, EmptyState, ListCardHeader, SearchField, SectionHeader, Segmented, Spinner, StatusDot } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import ClientIcon from '$lib/ClientIcon.svelte'
  import { formatTime } from '@mcp-gateway/ui/views/logs'
  import { StepCard, fmtMs, opColor, Waterfall } from '@mcp-gateway/ui/views/traces'
  import {
    clientName, defaultSpan, stepDetail, waterfallSpan, stateLabel, stateTone, taskForRequest, tasksOfMerged, type TraceTask,
  } from './model'
  import { tracesState as st } from './state.svelte'

  let { path }: PageProps = $props()

  const s = $derived(scenario())
  let loading = $state(false)
  let error = $state('')
  let generation = 0
  const remote = $derived(st.remoteByScenario[s] ?? [])
  const cursor = $derived(st.cursorByScenario[s] ?? '')

  async function readPage(sc: typeof s, before = '') {
    const request = ++generation
    loading = true
    error = ''
    try {
      const page = await tracePage(sc, before)
      if (request !== generation) return
      const prev = st.remoteByScenario[sc] ?? []
      st.remoteByScenario[sc] = before ? [...prev, ...(page.items ?? [])] : (page.items ?? [])
      st.cursorByScenario[sc] = page.has_more ? page.next_cursor : ''
      st.loadedScenarios[sc] = true
    } catch (cause) {
      if (request === generation) error = String(cause)
    } finally {
      if (request === generation) loading = false
    }
  }
  $effect(() => {
    const sc = s
    void readPage(sc)
    return () => { generation++ }
  })
  const source = $derived(tasksOfMerged(eventsOf(s), remote))
  const tasks = $derived(source.tasks)

  const clients = $derived([...new Set(tasks.map((x) => x.agent).filter(Boolean))].sort())
  const labels = $derived([t('ops.filter-all'), ...clients.map(clientName)])
  const clientIdx = $derived(st.clientIdx >= labels.length ? 0 : st.clientIdx)
  const client = $derived(clientIdx > 0 ? clients[clientIdx - 1] : '')

  function matches(task: TraceTask): boolean {
    if (client && task.agent !== client) return false
    const q = st.query.trim().toLowerCase()
    if (!q || `${task.title} ${clientName(task.agent)} ${task.repo}`.toLowerCase().includes(q)) return true
    return task.requests.some((r) => r.event.title.toLowerCase().includes(q))
  }
  const filtered = $derived(tasks.filter(matches))

  // Active task: the one holding the selected request, else the selected task id, else the first.
  const activeIdx = $derived.by(() => {
    const group = st.taskId.split('/')[0]
    const byReq = taskForRequest(filtered, group, st.spanId)
    if (byReq >= 0) return byReq
    return Math.max(0, filtered.findIndex((x) => x.id === st.taskId))
  })
  const active = $derived<TraceTask | undefined>(filtered[activeIdx])
  const activeSpan = $derived(active && taskForRequest([active], active.turn, st.spanId) >= 0 ? st.spanId : active ? defaultSpan(active) : '')

  function selectTask(task: TraceTask) {
    st.taskId = task.id
    st.spanId = defaultSpan(task)
  }

  // OpenTrace handoff.
  $effect(() => {
    const [group, spanId] = path
    if (!group || !spanId) {
      if (active && (st.taskId !== active.id || st.spanId !== activeSpan)) {
        st.taskId = active.id
        st.spanId = activeSpan
      }
      return
    }
    untrack(() => {
      const i = taskForRequest(tasks, group, spanId)
      if (i >= 0) {
        st.query = ''
        st.clientIdx = 0
        st.taskId = tasks[i].id
        st.spanId = spanId
      }
    })
    route.go('/app/traces')
  })

  const legend = [
    { color: opColor('discover'), label: t('ops.verb-discover') },
    { color: opColor('schema'), label: t('ops.verb-schema') },
    { color: opColor('invoke'), label: t('ops.verb-invoke') },
    { color: 'var(--sail-danger-ink)', label: t('ops.status-error') },
    { color: 'var(--sail-success-border)', label: t('ops.trace-legend-gateway') },
    { color: 'var(--sail-warning-ink)', label: t('ops.trace-legend-gateway-slow') },
    { color: 'var(--sail-accent-border)', label: t('ops.trace-legend-batch') },
  ]

  const position = (task: TraceTask) => (task.of > 1 ? t('ops.trace-task-position', task.index, task.of) : '')
  const selectedRequest = $derived(active?.requests.find(req => req.trace.root.span_id === activeSpan))
</script>

<div class="page">
  <SectionHeader title={t('nav.traces')}>
    {#snippet right()}
      <div class="hright">
        {#if loading}<Spinner size={13} label={t('ops.loading')} />{/if}
        <div class="search"><SearchField bind:value={st.query} placeholder={t('ops.trace-search')} /></div>
        {#if labels.length > 2}<Segmented options={labels} bind:value={st.clientIdx} />{/if}
      </div>
    {/snippet}
  </SectionHeader>

  {#if error}<AlertBox tone="danger" title={t('nav.traces')} detail={error} actionLabel={t('common.retry')} actionDisabled={loading} onaction={() => void readPage(s, cursor)} />{/if}
  {#if cursor}
    <div><Button loading={loading} onclick={() => readPage(s, cursor)}>{t('ops.load-more', 200)}</Button></div>
  {/if}
  {#if tasks.length === 0}
    {#if loading}
      <div class="loading-box"><Spinner size={14} label={t('ops.loading')} /><span>{t('ops.loading')}</span></div>
    {:else if !error}
      <EmptyState
        title={t('ops.trace-empty')}
        description={t('ops.trace-empty-detail')}
        actionLabel={source.ungrouped > 0 ? t('ops.trace-ungrouped-open') : ''}
        onaction={() => route.go('/app/logs')}
      />
    {/if}
  {:else if filtered.length === 0 || !active}
    {#if !loading}
      <EmptyState title={t('ops.trace-no-match')} actionLabel={t('ops.clear-filters')} onaction={() => { st.query = ''; st.clientIdx = 0 }} />
    {/if}
  {:else}
    <div class="split">
      <div class="list sail-elev-card">
        <ListCardHeader title={t('ops.trace-tasks')} note={String(filtered.length)} />
        <div class="scroll sail-scroll">
          {#each filtered as task (task.id)}
            {@const tone = stateTone(task.state)}
            {@const sel = task.id === active.id}
            <button class="row" class:sel type="button" onclick={() => selectTask(task)}>
              <div class="r1">
                <StatusDot color={tone.dot} />
                <span class="rtitle" title={task.title}>{task.title}</span>
                <span class="rtime">{formatTime(new Date(task.start).toISOString())}</span>
              </div>
              <div class="r2">
                <ClientIcon id={task.agent} />
                <span class="meta tnum">{[clientName(task.agent), position(task), t('ops.trace-steps-count', task.requests.length), fmtMs(task.end - task.start)].filter(Boolean).join(' · ')}</span>
                {#if task.errors > 0 && task.state === 'done'}<span class="errs tnum">{t('ops.trace-errors-count', task.errors)}</span>{/if}
                {#if task.state !== 'done' && task.state !== 'not_run'}<Badge tone={tone.tone} label={stateLabel(task.state)} />{/if}
              </div>
            </button>
          {/each}
          {#if source.ungrouped > 0}
            <div class="ungrouped">
              <div class="ug1">
                <span class="ugt">{t('ops.trace-ungrouped')}</span>
                <span class="ugn">{source.ungrouped}</span>
              </div>
              <span class="ugd">{t('ops.trace-ungrouped-detail')}</span>
              <div class="ugb"><Button size="sm" onclick={() => route.go('/app/logs')}>{t('ops.trace-ungrouped-open')}</Button></div>
            </div>
          {/if}
        </div>
      </div>

      <div class="detail sail-elev-card">
        <div class="dh">
          <span class="dtitle">{active.title}</span>
          <span class="dmeta tnum">{[clientName(active.agent), active.repo, position(active), formatTime(new Date(active.start).toISOString())].filter(Boolean).join(' · ')}</span>
        </div>
        <div class="tiles">
          {@render tile(t('ops.trace-result-label'), stateLabel(active.state), t('ops.trace-steps-count', active.requests.length), false)}
          {@render tile(t('ops.trace-first-success'), active.firstSuccess ? fmtMs(active.firstSuccess - active.start) : '—', t('ops.trace-total', fmtMs(active.end - active.start)), true)}
          {@render tile(t('ops.trace-attempt-counts'), `${active.discover} / ${active.schema} / ${active.invoke}`, active.errors > 0 ? t('ops.trace-errors-count', active.errors) : t('ops.trace-no-errors'), true)}
        </div>
        <div class="tl">
          <span class="tlt">{t('ops.trace-timeline')}</span>
          <div class="legend">
            {#each legend as item (item.label)}
              <span class="li"><span class="sw" style:background={item.color}></span><span class="ll">{item.label}</span></span>
            {/each}
          </div>
          <Waterfall start={active.start} end={active.end} spans={active.requests.map(waterfallSpan)} selected={activeSpan} onselect={(id) => (st.spanId = id)} />
        </div>
        <StepCard step={selectedRequest ? stepDetail(selectedRequest, active.start) : undefined}>
          {#snippet actions()}
            {#if selectedRequest}<Button size="sm" onclick={() => route.go(`/app/logs/event/${selectedRequest!.event.id}`)}>{t('ops.trace-open-event')}</Button>{/if}
          {/snippet}
        </StepCard>
        {#if active.state === 'pending'}
          <AlertBox
            tone="warning"
            detail={t('ops.trace-ending-pending', active.pendingApprovalId)}
            actionLabel={t('ops.goto-approval')}
            onaction={() => route.go(active.pendingApprovalId ? `/app/logs/approval/${encodeURIComponent(active.pendingApprovalId)}` : '/app/logs')}
          />
        {:else if active.state === 'failed'}
          <AlertBox tone="danger" detail={t('ops.trace-ending-failed')} />
        {/if}
      </div>
    </div>
  {/if}
</div>

{#snippet tile(label: string, value: string, sub: string, mono: boolean)}
  <div class="tile">
    <span class="tl1">{label}</span>
    <span class="tv tnum" class:mono>{value}</span>
    <span class="ts tnum">{sub}</span>
  </div>
{/snippet}

<style>
  .page { display: flex; flex-direction: column; gap: var(--sail-space-6); width: 100%; }
  .hright { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--sail-space-2); }
  .search { width: 224px; }
  .split { display: flex; align-items: flex-start; width: 100%; gap: var(--sail-space-5); }
  .list { display: flex; flex-direction: column; width: 376px; flex-shrink: 0; border-radius: var(--sail-radius-lg); background: var(--sail-bg-surface); overflow: hidden; }
  .scroll { width: 100%; max-height: calc(100vh - 200px); overflow-y: auto; }
  .row {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-1);
    border: 0;
    border-bottom: 1px solid var(--sail-divider);
    background: transparent;
    text-align: left;
    cursor: pointer;
    contain: layout style paint;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .row.sel { background: var(--sail-bg-hover); box-shadow: inset 2px 0 0 var(--sail-accent); }
  .row:hover:not(.sel) { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .loading-box { display: flex; align-items: center; justify-content: center; gap: var(--sail-space-2); padding: var(--sail-space-6); color: var(--sail-ink-muted); font-size: var(--sail-text-xs); }
  .row:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .r1 { display: flex; align-items: center; width: 100%; gap: var(--sail-space-2); }
  .rtitle { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .rtime { flex-shrink: 0; font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .r2 { display: flex; flex-wrap: wrap; align-items: center; width: 100%; gap: var(--sail-space-1_5); padding-left: 14px; }
  .meta { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .errs { font-size: var(--sail-text-xs); color: var(--sail-danger-ink); white-space: nowrap; }
  .ungrouped { display: flex; flex-direction: column; width: 100%; padding: var(--sail-space-3) var(--sail-space-4); gap: var(--sail-space-1_5); border-top: 1px solid var(--sail-divider); }
  .ug1 { display: flex; justify-content: space-between; width: 100%; }
  .ugt { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-faint); }
  .ugn { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); font-variant-numeric: tabular-nums; }
  .ugd { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .ugb { display: flex; }

  .detail {
    display: flex;
    flex-direction: column;
    flex: 1 1 0;
    min-width: 0;
    padding: var(--sail-space-5);
    gap: var(--sail-space-4);
    border-radius: var(--sail-radius-lg);
    background: var(--sail-bg-surface);
  }
  .dh { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-1); }
  .dtitle { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .dmeta { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tiles { display: flex; flex-wrap: wrap; width: 100%; gap: var(--sail-space-3); }
  .tile {
    display: flex;
    flex-direction: column;
    flex: 1 1 0;
    min-width: 136px;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-1);
    border-radius: var(--sail-radius-md);
    background: var(--sail-bg-subtle);
    border: 1px solid var(--sail-divider);
  }
  .tl1 { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); white-space: nowrap; }
  .tv { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); white-space: nowrap; }
  .ts { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; }
  .tl { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-2); }
  .tlt { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); }
  .legend { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sail-space-3); }
  .li { display: inline-flex; align-items: center; gap: var(--sail-space-1_5); }
  .sw { width: 8px; height: 8px; border-radius: var(--sail-radius-xs); flex-shrink: 0; }
  .ll { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); white-space: nowrap; }
</style>
