<script lang="ts">

  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { untrack } from 'svelte'
  import type { PageProps } from '../index'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { scenario } from '$data/scenario.svelte'
  import { queryActivity, refreshActivity, decideApproval, approvals as approvalsOf, events as eventsOf, pendingApprovals, approvalRevision, fetchPendingApprovals, syncState } from '$data/events'
  import { reposStore } from '../repos/store.svelte'
  import { servers as serversOf, toolByIdMap } from '$data/services'
  import type { Approval, Event } from '$data/types'
  import { AlertBox, Badge, Button, EmptyState, ListCardHeader, QuietStatus, SectionHeader, Spinner, StatusDot } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { traceVerb } from '../traces/model'
  import ApprovalQueue from './ApprovalQueue.svelte'
  import LogFilters from './LogFilters.svelte'
  import { formatTime, isErrorStatus, rowDotColor } from '@mcp-gateway/ui/views/logs'
  import EventInspector from './EventInspector.svelte'
  import PolicyEffect from './PolicyEffect.svelte'
  import { APPROVAL_PENDING, eventSearchText } from './parse'
  import { DECISIONS, DECISION_APPROVE_IDX, DEFAULT_LIMIT, PROTOCOLS, REPO_UNBOUND, logsState as st } from './state.svelte'

  let { path }: PageProps = $props()

  const s = $derived(scenario())
  let loading = $state(false)
  let pendingDebounce = $state(false)
  let queryError = $state('')
  let version = 0
  let debounceTimer: ReturnType<typeof setTimeout> | undefined
  const local = $derived(eventsOf(s))
  const headId = $derived(local[0]?.id ?? '')
  const events = $derived(st.remote ?? (st.hostWindow ? [] : local))
  const repos = $derived(reposStore(s).repositories)
  const toolById = $derived(toolByIdMap(s))

  // Approvals with the local approve / deny decisions applied (stand-in for the API).
  const approvals = $derived<Approval[]>(approvalsOf(s).map((a) => {
    const d = st.decided[a.id]
    return d ? { ...a, status: d.status, decided_by: 'desktop-admin', decided_at: d.at, decision_note: d.note } : a
  }))
  const preview = $derived(approvalsOf(s).filter(a => a.status === APPROVAL_PENDING))
  const overflow = $derived(pendingApprovals(s) > preview.length)
  const revision = $derived(approvalRevision(s))
  let fullQueue = $state.raw<Approval[] | null>(null)
  let queueRetry = $state(0)
  let queueError = $state('')
  $effect(() => {
    const sc = s
    void revision
    void queueRetry
    fullQueue = null
    queueError = ''
    if (!overflow) return
    let active = true
    fetchPendingApprovals(sc).then(rows => { if (active) fullQueue = rows ?? [] })
      .catch(error => { if (active) queueError = String(error) })
    return () => { active = false }
  })
  const pending = $derived((fullQueue ?? preview).filter(a => !st.decided[a.id]))

  // buildLogsFilterOptions: label -> key maps, duplicates get "(id)".
  const repoOpts = $derived.by(() => {
    const all = t('ops.filter-all')
    const unbound = t('policy.repo-unbound')
    const map = new Map<string, string>([[all, ''], [unbound, REPO_UNBOUND]])
    for (const r of repos) {
      let lbl = r.name || r.id
      if (map.has(lbl)) lbl = `${lbl} (${r.id})`
      map.set(lbl, r.id)
    }
    return map
  })
  const serviceOpts = $derived.by(() => {
    const map = new Map<string, string>([[t('ops.filter-all'), '']])
    for (const v of serversOf(s)) {
      let lbl = v.name || v.id
      if (map.has(lbl)) lbl = `${lbl} (${v.id})`
      map.set(lbl, v.id)
    }
    return map
  })
  const repoLabels = $derived([...repoOpts.keys()])
  const serviceLabels = $derived([...serviceOpts.keys()])

  // syncLabels: drop a selection whose repo or service no longer exists.
  $effect(() => {
    if (!repoOpts.has(st.repoLabel)) st.repoLabel = repoLabels[0]
    if (!serviceOpts.has(st.serviceLabel)) st.serviceLabel = serviceLabels[0]
  })

  const queryParam = $derived(st.query.trim())
  const queryLower = $derived(queryParam.toLowerCase())
  const protocolParam = $derived(PROTOCOLS[st.protocolIdx] ?? '')
  const decisionParam = $derived(DECISIONS[st.decisionIdx] ?? '')
  const repoKey = $derived(repoOpts.get(st.repoLabel) ?? '')
  const repoIDParam = $derived(repoKey === REPO_UNBOUND ? '' : repoKey)
  const serviceIDParam = $derived(serviceOpts.get(st.serviceLabel) ?? '')
  const kindParam = $derived(st.configOnly ? 'config' : '')
  const filterKey = $derived(`${s}\0${queryParam}\0${protocolParam}\0${decisionParam}\0${repoIDParam}\0${serviceIDParam}\0${kindParam}\0${st.hostWindow?.RequestHost}\0${st.hostWindow?.Since}\0${st.hostWindow?.Until}`)

  function currentFilter() {
    return {
      ...st.hostWindow, Query: queryParam, Protocol: protocolParam, Decision: decisionParam,
      RepoID: repoIDParam, ServiceID: serviceIDParam,
      Kind: kindParam, Limit: DEFAULT_LIMIT,
    }
  }

  function matches(ev: Event): boolean {
    if (st.configOnly && ev.kind !== 'config') return false
    if (ev.kind === 'agent' && !st.showHandshakes) return false
    if (protocolParam && ev.protocol !== protocolParam) return false
    if (decisionParam && ev.decision !== decisionParam) return false
    if (repoKey === REPO_UNBOUND) { if (ev.repo_id) return false }
    else if (repoKey && ev.repo_id !== repoKey) return false
    if (serviceIDParam && ev.service_id !== serviceIDParam) return false
    if (!queryLower) return true
    return eventSearchText(ev).includes(queryLower)
  }

  async function fetchRows(sc: typeof s, params: ReturnType<typeof currentFilter>, before = '') {
    if (debounceTimer !== undefined) {
      clearTimeout(debounceTimer)
      debounceTimer = undefined
    }
    pendingDebounce = false
    const request = ++version
    loading = true
    queryError = ''
    try {
      const page = await queryActivity(sc, { ...params, Before: before })
      if (request !== version) return
      st.remote = before ? [...(st.remote ?? []), ...(page.items ?? [])] : (page.items ?? [])
      st.cursor = page.has_more ? page.next_cursor : ''
      queryError = ''
    } catch (error) {
      if (request === version) {
        queryError = error instanceof Error ? error.message : String(error)
      }
    } finally {
      if (request === version) loading = false
    }
  }
  $effect(() => {
    const fk = filterKey
    const head = headId
    const filterChanged = fk !== st.lastFilterKey
    const headChanged = head !== st.lastHeadId
    const hasCache = st.remote !== undefined
    st.lastFilterKey = fk
    st.lastHeadId = head

    if (hasCache && !filterChanged && (!headChanged || st.paginated)) return

    const sc = untrack(() => s)
    const params = untrack(() => currentFilter())
    if (filterChanged) {
      st.paginated = false
      st.cursor = ''
      version++
    }
    if (debounceTimer !== undefined) {
      clearTimeout(debounceTimer)
      debounceTimer = undefined
    }
    pendingDebounce = true
    let effectRequest = 0
    const timer = setTimeout(() => {
      if (debounceTimer === timer) debounceTimer = undefined
      pendingDebounce = false
      effectRequest = version + 1
      void fetchRows(sc, params)
    }, hasCache && !filterChanged ? 0 : 160)
    debounceTimer = timer
    return () => {
      if (debounceTimer === timer) {
        clearTimeout(timer)
        debounceTimer = undefined
      }
      pendingDebounce = false
      if (effectRequest !== 0 && effectRequest === version) version++
    }
  })
  async function refreshRows() {
    st.paginated = false
    queryError = ''
    try {
      await refreshActivity()
      st.lastHeadId = local[0]?.id ?? ''
      await fetchRows(s, currentFilter())
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      queryError = msg
      toast(msg, 'danger')
    }
  }
  function more() {
    st.paginated = true
    st.limit += DEFAULT_LIMIT
    if (st.cursor) void fetchRows(s, currentFilter(), st.cursor)
  }

  const filtered = $derived(events.filter(matches))
  const errCount = $derived(events.filter((e) => isErrorStatus(e.status)).length)
  const active = $derived(filtered.find((e) => e.id === st.selectedId) ?? filtered[0])
  $effect(() => {
    if (active && active.id !== st.selectedId) st.selectedId = active.id
  })
  const visible = $derived(filtered.slice(0, st.limit))
  const hasMore = $derived(filtered.length > visible.length || st.cursor !== '')

  // Cross-page handoff arrives as path segments; apply once, then clean the URL.
  $effect(() => {
    const [kind, raw] = path
    if (!kind || !raw) return
    const id = decodeURIComponent(raw)
    untrack(() => {
      if (kind === 'host' && path[2] && path[3]) {
        version++
        st.showHost(id, decodeURIComponent(path[2]), decodeURIComponent(path[3]))
      } else if (kind === 'event') {
        st.selectedId = id
        const idx = events.findIndex((e) => e.id === id)
        if (idx >= 0) {
          if (!matches(events[idx])) st.resetFilters()
          if (events[idx].kind === 'agent') st.showHandshakes = true
          if (idx >= st.limit) st.limit = idx + 50
        }
      } else if (kind === 'approval') {
        st.resetFilters()
        st.decisionIdx = DECISION_APPROVE_IDX
        st.approvalSelected = id
        const ev = events.find((e) => e.approval_id === id)
        if (ev) st.selectedId = ev.id
      }
    })
    route.go('/app/logs')
  })

  async function decide(a: Approval, approve: boolean) {
    try {
      const result = await decideApproval(a.id, approve, (st.notes[a.id] ?? '').trim())
      if (result.status !== 'approved' && result.status !== 'denied') throw new Error(result.status)
      st.decided[a.id] = { status: result.status, note: result.decision_note, at: result.decided_at }
    } catch (error) { toast(String(error)); return }
    delete st.notes[a.id]
    toast(t(approve ? 'approval.toast-approved' : 'approval.toast-denied', a.id))
  }
</script>

<div class="page">
  <SectionHeader title={t('ops.logs-title')}>
    {#snippet right()}
      <div class="hright">
        {#if syncState.status === 'offline'}
          <span title={syncState.lastError}>
            <QuietStatus label={t('ops.sync-offline')} dotColor="var(--sail-danger-ink)" textColor="var(--sail-danger-ink)" />
          </span>
        {:else if syncState.status === 'retrying'}
          <span title={syncState.lastError}>
            <QuietStatus label={t('ops.sync-retrying')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-warning-ink)" />
          </span>
        {:else}
          <QuietStatus label={t('ops.auto-sync')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-muted)" />
        {/if}
        {#if loading || pendingDebounce}<Spinner size={13} label={t('ops.loading')} />{/if}
        {#if errCount > 0}<Badge tone="danger" label={t('ops.error-count', errCount)} />{/if}
        <Button size="sm" loading={loading} onclick={refreshRows}>{t('ops.refresh')}</Button>
      </div>
    {/snippet}
  </SectionHeader>

  {#if queueError}
    <AlertBox tone="danger" title={t('approval.queue-title')} detail={queueError} actionLabel={t('common.retry')} onaction={() => queueRetry++} />
  {/if}
  <ApprovalQueue {pending} onDecide={decide} />

  {#if st.cursor && filtered.length === 0}<Button size="sm" loading={loading} onclick={more}>{t('ops.load-more', DEFAULT_LIMIT)}</Button>{/if}
  {#if events.length > 0 || st.hasActiveFilters || st.showHandshakes}
    <LogFilters repoOptions={repoLabels} serviceOptions={serviceLabels} filtered={filtered.length} total={events.length} />
  {/if}

  {#if queryError}
    <AlertBox
      tone="danger"
      title={t('ops.logs-query-failed')}
      detail={queryError}
      actionLabel={t('common.retry')}
      actionDisabled={loading}
      onaction={() => void fetchRows(s, currentFilter())}
    />
  {/if}

  {#if filtered.length === 0}
    {#if loading || pendingDebounce}
      <div class="loading-box"><Spinner size={14} label={t('ops.loading')} /><span>{t('ops.loading')}</span></div>
    {:else if !queryError}
      {#if events.length === 0}
        <EmptyState title={t('ops.no-requests')} actionLabel={t('ops.goto-playground')} onaction={() => route.go('/app/playground')} />
      {:else}
        <EmptyState title={t('ops.no-matching-logs')} actionLabel={st.hasActiveFilters ? t('ops.clear-filters') : ''} onaction={() => st.resetFilters()} />
      {/if}
    {/if}
  {:else}
    <div class="split">
      <div class="timeline sail-elev-card">
        <ListCardHeader title={t('ops.timeline')} note={t('ops.entries-count', filtered.length)} />
        <div class="scroll sail-scroll">
          {#each visible as ev, i (ev.id)}
            {@const sel = active?.id === ev.id}
            {@const last = i === visible.length - 1 && !hasMore}
            <button class="row" class:sel class:last type="button" onclick={() => (st.selectedId = ev.id)}>
              <div class="top">
                <div class="tl">
                  <StatusDot color={rowDotColor(ev)} />
                  <span class="verb">{traceVerb(ev.kind)}</span>
                  {#if ev.skill_id}<span class="skill mono">skill:{ev.skill_id}</span>{/if}
                  {#if ev.decision === 'deny' || ev.decision === 'approve'}
                    <PolicyEffect effect={ev.decision} />
                  {:else if isErrorStatus(ev.status)}
                    <Badge tone="danger" label={t('ops.status-error')} />
                  {/if}
                </div>
                <div class="tr">
                  <span class="dur mono">{ev.duration_ms} ms</span>
                  <span class="time">{formatTime(ev.time)}</span>
                </div>
              </div>
              <span class="title" class:sel class:mono={ev.kind !== 'discover'}>{ev.title.trim() || ev.id}</span>
            </button>
          {/each}
          {#if hasMore}
            <div class="more"><Button size="sm" loading={loading} onclick={more}>{t('ops.load-more', Math.max(st.cursor ? DEFAULT_LIMIT : 0, filtered.length - visible.length))}</Button></div>
          {/if}
        </div>
      </div>
      {#if active}
        <EventInspector ev={active} {toolById} {repos} {approvals} {events} />
      {/if}
    </div>
  {/if}
</div>


<style>
  .page { display: flex; flex-direction: column; gap: var(--sail-space-6); width: 100%; }
  .hright { display: flex; align-items: center; gap: var(--sail-space-3); }
  .split { display: flex; align-items: flex-start; width: 100%; gap: var(--sail-space-5); }
  .timeline { display: flex; flex-direction: column; width: 376px; flex-shrink: 0; border-radius: var(--sail-radius-lg); background: var(--sail-bg-surface); overflow: hidden; }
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
  .row.last { border-bottom: 0; }
  .row.sel { background: var(--sail-bg-hover); box-shadow: inset 2px 0 0 var(--sail-accent); }
  .row:hover:not(.sel) { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .loading-box { display: flex; align-items: center; justify-content: center; gap: var(--sail-space-2); padding: var(--sail-space-6); color: var(--sail-ink-muted); font-size: var(--sail-text-xs); }
  .row:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .top { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .tl { display: flex; align-items: center; gap: var(--sail-space-1_5); min-width: 0; }
  .tr { display: flex; align-items: center; gap: var(--sail-space-2); flex-shrink: 0; }
  .verb { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .skill { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .dur { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .time { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .title.mono { font-size: var(--sail-text-xs); }
  .title.sel { color: var(--sail-ink-strong); }
  .more { display: flex; justify-content: center; width: 100%; padding: var(--sail-space-3) var(--sail-space-4); }
</style>
