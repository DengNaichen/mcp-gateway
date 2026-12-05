<script lang="ts">
  // Tool catalog: port of cmd/gateway-desktop/internal/catalog (list.go, model.go, detail.go, kpi.go).
  import type { PageProps } from '../index'
  import { t } from '$lib/i18n'
  import { route } from '$lib/router.svelte'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { servers as serversOf, tools as toolsOf } from '$lib/mock/services'
  import { approveRules, toolHitCounts } from '$lib/mock/catalog'
  import type { Tool } from '$lib/mock/types'
  import { Button, Card, EmptyState, ListCardHeader, SearchField, SectionHeader, Segmented } from '$lib/sail'
  import '$lib/sail/sail.css'
  import DetailPanel from './DetailPanel.svelte'
  import FilterSelect from './FilterSelect.svelte'
  import KpiCard from './KpiCard.svelte'
  import Toast from './Toast.svelte'
  import ToolRow from './ToolRow.svelte'
  import { PAGE_SIZE, filterAndSort, toolMatchesApproveRule, type Filters } from './logic'

  let { path }: PageProps = $props()

  const s = $derived(scenario())
  const servers = $derived(serversOf(s))
  const baseTools = $derived(toolsOf(s))
  const hits = $derived(toolHitCounts(s))
  const rules = $derived(approveRules(s))

  // Local overrides stand in for POST /api/servers/{id}/tools and PUT tool.
  let enabledOv = $state<Record<string, boolean>>({})
  let patchOv = $state<Record<string, Partial<Tool>>>({})
  let togglingIDs = $state<Record<string, boolean>>({})
  const tools = $derived(baseTools.map((x) => ({ ...x, ...patchOv[x.id], enabled: enabledOv[x.id] ?? x.enabled })))

  let query = $state('')
  let serverFilter = $state('all')
  let statusIdx = $state(0)
  let accessIdx = $state(0)
  let sortIdx = $state(0)
  let showDemo = $state(false)
  let pageNo = $state(1)
  let selectedId = $state('')
  let panelCollapsed = $state(false)
  let toast = $state('')
  let toastTimer: ReturnType<typeof setTimeout> | undefined

  function notify(msg: string) {
    toast = msg
    clearTimeout(toastTimer)
    toastTimer = setTimeout(() => (toast = ''), 2200)
  }

  // Pending intents (focusTool / applyFilterIntent): #/app/catalog/<tool id>?server=&access=ro|rw
  $effect(() => {
    const toolId = path[0] ? decodeURIComponent(path[0]) : ''
    const srvParam = route.param('server')
    const acc = route.param('access')
    if (!toolId && !srvParam && !acc) return
    const byId = new Map(servers.map((x) => [x.id, x]))
    if (toolId) {
      const target = baseTools.find((x) => x.id === toolId)
      const sid = target?.server_id ?? srvParam
      query = ''
      statusIdx = 0
      accessIdx = 0
      pageNo = 1
      serverFilter = sid || 'all'
      if (sid && byId.get(sid)?.demo) showDemo = true
      selectedId = toolId
      panelCollapsed = false
    } else {
      if (srvParam) {
        serverFilter = srvParam
        if (byId.get(srvParam)?.demo) showDemo = true
        if (!acc) accessIdx = 0
      }
      if (acc) accessIdx = acc === 'ro' ? 1 : acc === 'rw' ? 2 : 0
      pageNo = 1
    }
  })

  const serverById = $derived(new Map(servers.map((x) => [x.id, x])))
  const realServers = $derived(servers.filter((x) => !x.demo))
  const demoServers = $derived(servers.filter((x) => x.demo))
  const realIds = $derived(new Set(realServers.map((x) => x.id)))

  const stats = $derived.by(() => {
    const real = tools.filter((x) => realIds.has(x.server_id))
    const enabled = real.filter((x) => x.enabled)
    return {
      realToolCount: real.length,
      enabledRealCount: enabled.length,
      closedRealCount: Math.max(0, real.length - enabled.length),
      roEnabledCount: enabled.filter((x) => x.read_only).length,
      rwEnabledCount: enabled.filter((x) => !x.read_only).length,
      hitRealToolCount: real.filter((x) => (hits[x.id] ?? 0) > 0).length,
    }
  })

  const serverOptions = $derived([
    { value: 'all', label: t('ops.all-services') },
    ...(showDemo ? servers : realServers).map((x) => ({ value: x.id, label: (x.name || x.id) + (x.demo ? ' (DEMO)' : '') })),
  ])

  // showDemo turned off while filtering on a demo server: reset the filter.
  $effect(() => {
    if (!showDemo && serverFilter !== 'all') {
      const srv = serverById.get(serverFilter)
      if (!srv || srv.demo) serverFilter = 'all'
    }
  })
  // Reset pagination when any filter or sort parameter changes.
  $effect(() => {
    void [query.trim(), serverFilter, statusIdx, accessIdx, sortIdx, showDemo]
    pageNo = 1
  })

  const filters: Filters = $derived({ query, serverFilter, statusIdx, accessIdx, sortIdx, showDemo })
  const filtered = $derived(filterAndSort(tools, serverById, hits, filters))
  const totalPages = $derived(Math.max(1, Math.ceil(filtered.length / PAGE_SIZE)))
  const page = $derived(Math.max(1, Math.min(pageNo, totalPages)))
  const startIdx = $derived((page - 1) * PAGE_SIZE)
  const endIdx = $derived(Math.min(filtered.length, startIdx + PAGE_SIZE))
  const paged = $derived(filtered.slice(startIdx, endIdx))

  const selected = $derived.by(() => {
    if (panelCollapsed || filtered.length === 0) return null
    const hit = filtered.find((x) => x.id === selectedId)
    if (hit) return hit
    // A status filter may hide the tool being inspected: look in the full registry.
    const any = tools.find((x) => x.id === selectedId)
    if (any && (showDemo || !serverById.get(any.server_id)?.demo)) return any
    return filtered[0]
  })

  const hasActiveFilters = $derived(query.trim() !== '' || serverFilter !== 'all' || statusIdx !== 0 || accessIdx !== 0)
  function resetFilters() {
    query = ''
    serverFilter = 'all'
    statusIdx = 0
    accessIdx = 0
    pageNo = 1
  }

  function toggleTool(target: Tool) {
    if (togglingIDs[target.id]) return
    const want = !target.enabled
    togglingIDs[target.id] = true
    setTimeout(() => {
      enabledOv[target.id] = want
      delete togglingIDs[target.id]
      notify(t(want ? 'ops.tool-enabled-toast' : 'ops.tool-disabled-toast', target.name))
    }, 350)
  }
  function saveTool(target: Tool, patch: Pick<Tool, 'description' | 'read_only' | 'tags'>) {
    patchOv[target.id] = { ...patchOv[target.id], ...patch }
    notify(t('ops.contract-saved-toast', target.name))
  }
  const flip = (cur: number, to: number) => (cur === to ? 0 : to)
</script>

<SectionHeader title={t('ops.catalog-title')}>
  {#snippet right()}
    <Button size="sm" onclick={() => route.go('/app/services')}>{t('ops.services')}</Button>
    <Button size="sm" onclick={() => route.go('/app/playground')}>{t('ops.playground')}</Button>
  {/snippet}
</SectionHeader>

<div class="kpis">
  <KpiCard label={t('ops.enabled-over-total')} value={`${stats.enabledRealCount} / ${stats.realToolCount}`} hint={t('ops.disabled-count', stats.closedRealCount)} onclick={() => (statusIdx = flip(statusIdx, 1))} />
  <KpiCard label={t('ops.read-only-tools')} value={`${stats.roEnabledCount}`} onclick={() => (accessIdx = flip(accessIdx, 1))} />
  <KpiCard label={t('ops.write-tools')} value={`${stats.rwEnabledCount}`} tone={stats.rwEnabledCount > 0 ? 'warning' : 'neutral'} onclick={() => (accessIdx = flip(accessIdx, 2))} />
  <KpiCard label={t('ops.recent-hits')} value={`${stats.hitRealToolCount}`} onclick={() => (sortIdx = 0)} />
</div>

<Card>
  <div class="bar">
    <div class="grp">
      <div class="search"><SearchField bind:value={query} placeholder={t('ops.search-tools-placeholder')} /></div>
      <FilterSelect options={serverOptions} bind:value={serverFilter} label={t('ops.all-services')} />
      <Segmented options={[t('ops.filter-all'), t('ops.filter-enabled'), t('ops.filter-disabled')]} bind:value={statusIdx} />
      <Segmented options={[t('ops.filter-all'), t('ops.read-only'), t('ops.write-access')]} bind:value={accessIdx} />
    </div>
    <div class="grp">
      <Segmented options={[t('ops.sort-by-hits'), t('ops.sort-by-name')]} bind:value={sortIdx} />
      {#if demoServers.length > 0}
        <label class="chk"><input type="checkbox" bind:checked={showDemo} />{t('ops.demo-tools')}</label>
      {/if}
      {#if hasActiveFilters}<Button onclick={resetFilters}>{t('ops.reset')}</Button>{/if}
      {#if panelCollapsed && filtered.length > 0}<Button onclick={() => (panelCollapsed = false)}>{t('ops.expand-details')}</Button>{/if}
    </div>
  </div>
</Card>

{#if filtered.length === 0}
  {#if !showDemo && stats.realToolCount === 0 && tools.length > 0}
    <EmptyState title={t('ops.no-real-upstream-tools')} actionLabel={t('ops.show-demo-tools')} onaction={() => (showDemo = true)} />
  {:else if hasActiveFilters}
    <EmptyState title={t('ops.no-matching-tools')} actionLabel={t('ops.clear-filters')} onaction={resetFilters} />
  {:else}
    <EmptyState title={t('ops.no-matching-tools')} />
  {/if}
{:else}
  <div class="bench">
    <div class="table sail-elev-card">
      <ListCardHeader title={t('ops.tool-list')} note={t('ops.items-count', filtered.length)} />
      {#each paged as tool, idx (tool.id + '#' + idx)}
        <ToolRow
          {tool}
          srv={serverById.get(tool.server_id)}
          hits={hits[tool.id] ?? 0}
          maxDescLines={selected ? 1 : 2}
          selected={selected?.id === tool.id}
          last={idx === paged.length - 1 && totalPages <= 1}
          needsApproval={toolMatchesApproveRule(tool, rules)}
          toggling={!!togglingIDs[tool.id]}
          ontoggle={() => toggleTool(tool)}
          onselect={() => { selectedId = tool.id; panelCollapsed = false }}
          ontogglepanel={() => {
            if (selected?.id === tool.id) panelCollapsed = true
            else { selectedId = tool.id; panelCollapsed = false }
          }}
        />
      {/each}
      {#if totalPages > 1}
        <div class="pager">
          <span class="pn">{startIdx + 1}–{endIdx} / {filtered.length}</span>
          <div class="pb">
            <span class="pn">{t('ops.page-indicator', page, totalPages)}</span>
            <Button size="sm" disabled={page <= 1} onclick={() => (pageNo = page - 1)}>{t('ops.prev-page')}</Button>
            <Button size="sm" disabled={page >= totalPages} onclick={() => (pageNo = page + 1)}>{t('ops.next-page')}</Button>
          </div>
        </div>
      {/if}
    </div>
    {#if selected}
      <DetailPanel
        tool={selected}
        srv={serverById.get(selected.server_id)}
        hits={hits[selected.id] ?? 0}
        toggling={!!togglingIDs[selected.id]}
        ontoggle={() => toggleTool(selected)}
        onclose={() => (panelCollapsed = true)}
        onnotify={notify}
        onsandbox={() => route.go('/app/playground')}
        onservice={() => route.go(`/app/services/${selected.server_id}`)}
        onsave={(p) => saveTool(selected, p)}
      />
    {/if}
  </div>
{/if}

<Toast message={toast} />

<style>
  .kpis { display: flex; flex-wrap: wrap; align-items: stretch; width: 100%; gap: 16px; }
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; gap: 10px; }
  .grp { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
  .search { width: 230px; }
  .chk { display: inline-flex; align-items: center; gap: 6px; font-size: 12.5px; color: var(--sail-ink-body); cursor: pointer; }
  .chk input { accent-color: var(--sail-accent); margin: 0; }
  .bench { display: flex; align-items: flex-start; width: 100%; gap: 22px; }
  .table { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; border-radius: 10px; background: var(--sail-bg-surface); overflow: hidden; }
  .pager { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 12px 20px; }
  .pb { display: flex; align-items: center; gap: 8px; }
  .pn { font-size: 12px; color: var(--sail-ink-muted); font-feature-settings: 'tnum'; }
</style>
