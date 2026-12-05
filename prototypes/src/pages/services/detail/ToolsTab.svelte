<script lang="ts">
  // renderServiceToolsTab: toolbar (search, filter, batch), hairline rows, pager.
  import { t } from '$lib/i18n'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { policies } from '$lib/mock/scopes'
  import { toolMatchesApproveRule } from '$lib/policy'
  import { Badge, Button, DescSummary, EmptyState, FlushCard, SearchField, Segmented, Toggle } from '$lib/sail'
  import { filterTools, isCLI, paginate, TOOL_PAGE_SIZE } from './model'
  import { type View } from './store.svelte'
  import type { Tool } from '$lib/mock/types'
  import type { Busy } from './busy'
  import ToolEditModal from './ToolEditModal.svelte'
  import AddHttpToolModal from './AddHttpToolModal.svelte'

  let {
    v, busy, addHttpOpen = $bindable(false), onwhitelist, onsync,
  }: {
    v: View
    busy: Busy
    addHttpOpen?: boolean
    onwhitelist: (ids: string[], msg: string) => void
    onsync: () => void
  } = $props()

  let query = $state('')
  let filter = $state(0)
  let page = $state(1)
  let editing = $state<Tool | null>(null)

  const s = $derived(v.server)
  const approveRules = $derived(policies(scenario()).rules ?? [])
  const tools = $derived(v.tools)
  const enabledCount = $derived(tools.filter((x) => x.enabled).length)
  const visible = $derived(filterTools(tools, filter, query))
  const pg = $derived(paginate(visible, page, TOOL_PAGE_SIZE))
  const filterLabels = $derived([
    t('services.tools.filter_all', tools.length),
    t('services.tools.filter_enabled', enabledCount),
    t('services.tools.filter_disabled', tools.length - enabledCount),
    t('services.tools.filter_read_only'),
  ])

  function toggleOne(id: string, enable: boolean) {
    const ids = tools.filter((x) => (x.id === id ? enable : x.enabled)).map((x) => x.id)
    onwhitelist(ids, t(enable ? 'services.toast.tools_opened' : 'services.toast.tools_closed'))
  }
  function clearFilters() { query = ''; filter = 0; page = 1 }
</script>

<FlushCard>
  <div class="toolbar">
    <div class="tl">
      <div class="search"><SearchField bind:value={query} placeholder={t('services.tools.search')} /></div>
      <Segmented options={filterLabels} bind:value={filter} onchange={() => (page = 1)} />
    </div>
    {#if !s.demo && tools.length > 0}
      <div class="batch">
        <Button size="sm" disabled={busy.toolBatch} onclick={() => onwhitelist(tools.filter((x) => x.read_only).map((x) => x.id), t('services.toast.opened_read_only'))}>{t('services.tools.batch_read_only')}</Button>
        <Button size="sm" disabled={busy.toolBatch} onclick={() => onwhitelist(tools.map((x) => x.id), t('services.toast.opened_all_tools'))}>{t('services.tools.batch_open_all')}</Button>
        <Button size="sm" disabled={busy.toolBatch} onclick={() => onwhitelist([], t('services.toast.closed_all_tools'))}>{t('services.tools.batch_close_all')}</Button>
      </div>
    {/if}
  </div>

  {#if visible.length === 0}
    <div class="empty">
      {#if tools.length > 0}
        <EmptyState title={t('services.tools.no_match')} actionLabel={t('services.tools.clear_filters')} onaction={clearFilters} />
      {:else if s.kind === 'http' && !s.demo}
        <EmptyState title={t('services.tools.empty')} actionLabel={t('services.detail.add_http_tool')} onaction={() => (addHttpOpen = true)} />
      {:else}
        <EmptyState title={t('services.tools.not_synced')} actionLabel={t('services.detail.sync_tools')} onaction={onsync} />
      {/if}
    </div>
  {:else}
    {#each pg.items as tool, idx (tool.id)}
      <div class="trow" class:last={idx === pg.items.length - 1 && !pg.hasFooter}>
        <div class="main">
          <div class="name">
            <button class="nm" type="button" onclick={() => (editing = tool)}>{tool.name}</button>
            {#if !tool.read_only}<Badge tone="warning" label={t('common.write_operation')} />{/if}
            {#if toolMatchesApproveRule(tool, approveRules)}<Badge tone="warning" label={t('policy.needs-approval')} />{/if}
          </div>
          <DescSummary raw={tool.description} emptyFallback={t('services.tools.no_description')} maxLines={1} />
        </div>
        <div class="acts">
          {#if !s.demo}
            <Toggle checked={tool.enabled} label={t('services.tools.toggle', tool.name)} disabled={busy.toolBatch} onchange={(on) => toggleOne(tool.id, on)} />
          {/if}
          {#if !isCLI(s)}
            <Button size="sm" onclick={() => (editing = tool)}>{t('common.edit')}</Button>
          {/if}
        </div>
      </div>
    {/each}

    {#if pg.hasFooter}
      <div class="pager">
        <span class="pc tnum">{pg.start + 1}–{pg.end} / {visible.length}</span>
        <div class="pr">
          <span class="pc tnum">{t('services.tools.pager', pg.page, pg.totalPages)}</span>
          <Button size="sm" disabled={pg.page <= 1} onclick={() => (page = pg.page - 1)}>{t('common.prev_page')}</Button>
          <Button size="sm" disabled={pg.page >= pg.totalPages} onclick={() => (page = pg.page + 1)}>{t('common.next_page')}</Button>
        </div>
      </div>
    {/if}
  {/if}
</FlushCard>

{#if editing}
  <ToolEditModal {v} tool={editing} onclose={() => (editing = null)} />
{/if}
<AddHttpToolModal {v} bind:open={addHttpOpen} />

<style>
  .toolbar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; padding: 14px 20px; gap: 10px; border-bottom: 1px solid var(--sail-divider); }
  .tl { display: flex; align-items: center; flex: 1 1 240px; min-width: 240px; gap: 10px; }
  .search { flex: 1 1 0; min-width: 0; }
  .batch { display: flex; align-items: center; gap: 6px; }
  .empty { padding: 20px; }
  .trow { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 13px 20px; gap: 16px; border-bottom: 1px solid var(--sail-divider); }
  .trow.last { border-bottom: 0; }
  .trow:hover { background: var(--sail-bg-hover); }
  .main { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 4px; }
  .name { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .nm { padding: 0; border: 0; background: transparent; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 13px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; text-align: left; }
  .acts { display: flex; align-items: center; flex-shrink: 0; gap: 10px; }
  .pager { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 12px 20px; }
  .pr { display: flex; align-items: center; gap: 8px; }
  .pc { font-size: 12px; color: var(--sail-ink-muted); }
</style>
