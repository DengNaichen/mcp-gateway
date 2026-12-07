<script lang="ts">
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button, DescSummary, EmptyState, SearchField, Select, Toggle } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { toolDefaults } from '$data/services'
  import { toolHitCounts } from '$data/tool-hits'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import type { Tool } from '$data/types'
  import { compareToolNames, openServiceTool } from '../search'
  import { actions, buildView, type View } from './store.svelte'

  let { v, selectedId = '', onadd, onsync }: {
    v: View
    selectedId?: string
    onadd: () => void
    onsync: () => void
  } = $props()

  const PAGE_SIZE = 50
  let query = $state('')
  let kind = $state(0)
  let status = $state('all')
  let sort = $state('hits')
  let writeLimit = $state(PAGE_SIZE)
  let readLimit = $state(PAGE_SIZE)
  let menu = $state<HTMLDetailsElement>()

  $effect(() => {
    v.server.id
    query
    kind
    status
    sort
    writeLimit = PAGE_SIZE
    readLimit = PAGE_SIZE
  })

  const hits = $derived(toolHitCounts(v.sc))
  const defaultById = $derived(new Map(toolDefaults(v.sc, v.server.id).map((item) => [item.id, item])))
  const enabled = $derived(v.tools.filter((tool) => tool.enabled))
  const activeWrites = $derived(v.server.enabled && enabled.some((tool) => !tool.read_only))

  const statusScoped = $derived(v.tools.filter((tool) =>
    status === 'all' || tool.enabled === (status === 'enabled'),
  ))
  const scopedWriteCount = $derived(statusScoped.filter((tool) => !tool.read_only).length)
  const scopedReadCount = $derived(statusScoped.length - scopedWriteCount)

  const queryLower = $derived(query.trim().toLowerCase())
  const visible = $derived(v.tools.filter((tool) => (
    (kind === 0 || tool.read_only === (kind === 2)) &&
    (status === 'all' || tool.enabled === (status === 'enabled')) &&
    (!queryLower || `${tool.name} ${tool.description} ${tool.id}`.toLowerCase().includes(queryLower))
  )).sort((a, b) => (sort === 'hits' ? (hits[b.id] ?? 0) - (hits[a.id] ?? 0) : 0) || compareToolNames(a, b)))
  const writeTools = $derived(visible.filter((tool) => !tool.read_only))
  const readTools = $derived(visible.filter((tool) => tool.read_only))

  function isEdited(tool: Tool): boolean {
    const def = defaultById.get(tool.id)
    if (!def) return false
    return tool.description !== def.description || tool.read_only !== def.read_only
  }

  function clear() {
    query = ''
    kind = 0
    status = 'all'
  }

  async function batch(operation: string) {
    if (menu) menu.open = false
    const labels: Record<string, string> = {
      read: 'services.toast.opened_read_only',
      open: 'services.toast.opened_all_tools',
      close: 'services.toast.closed_all_tools',
      write: 'services.tools.closed_write',
    }
    const snapshot = v
    const before = enabled.map((tool) => tool.id)
    const after = v.tools.filter((tool) =>
      operation === 'open' || (tool.read_only && (operation === 'read' || (operation === 'write' && tool.enabled))),
    ).map((tool) => tool.id)
    const afterSet = new Set(after)
    if (before.length === after.length && before.every((id) => afterSet.has(id))) return
    try { await actions.setWhitelist(snapshot, after) } catch(error) { toast(String(error),'danger');return }
    toast(t(labels[operation]), 'default', {
      label: t('services.tools.undo'),
      async run() {
        const current = buildView(snapshot.sc, snapshot.server.id)
        const ids = current?.tools.filter((tool) => tool.enabled).map((tool) => tool.id)
        if (!current || ids?.length !== after.length || ids.some((id) => !afterSet.has(id))) {
          toast(t('services.tools.undo_conflict'))
          return
        }
        try { await actions.setWhitelist(current,before) } catch(error){toast(String(error),'danger');return}
        toast(t('services.tools.undo_done'))
      },
    })
  }
</script>

<svelte:window onclick={(event) => { if (menu && !menu.contains(event.target as Node)) menu.open = false }} />

<div class="toolbar">
  <div class="toolbar-left">
    <div class="search"><SearchField bind:value={query} placeholder={t('services.tools.search')} /></div>
    <div class="seg" role="tablist">
      <button type="button" role="tab" class="seg-opt tnum" class:on={kind === 0} aria-selected={kind === 0} onclick={() => (kind = 0)}>
        {t('services.tools.filter_all_count', statusScoped.length)}
      </button>
      <button type="button" role="tab" class="seg-opt tnum" class:on={kind === 1} aria-selected={kind === 1} onclick={() => (kind = 1)}>
        {#if activeWrites}<span class="write-dot" aria-hidden="true"></span>{/if}{t('services.tools.filter_write_count', scopedWriteCount)}
      </button>
      <button type="button" role="tab" class="seg-opt tnum" class:on={kind === 2} aria-selected={kind === 2} onclick={() => (kind = 2)}>
        {t('services.tools.filter_read_only_count', scopedReadCount)}
      </button>
    </div>
    <span class="status-select" class:filtered={status !== 'all'}>
      <Select bind:value={status} label={t('services.tools.status_all')} options={[
        { value: 'all', label: t('services.tools.status_all') },
        { value: 'enabled', label: t('services.tools.filter_enabled', enabled.length) },
        { value: 'disabled', label: t('services.tools.filter_disabled', v.tools.length - enabled.length) },
      ]} />
    </span>
    <Select bind:value={sort} label={t('services.tools.sort_hits')} options={[
      { value: 'hits', label: t('services.tools.sort_hits') },
      { value: 'name', label: t('services.tools.sort_name') },
    ]} />
  </div>
  {#if !v.server.demo && v.tools.length}
    <details bind:this={menu}>
      <summary class="sail-elev-control">{t('services.tools.bulk')} ▾</summary>
      <div class="menu sail-popover-surface">
        <button type="button" onclick={() => batch('read')}>{t('services.tools.batch_read_only')}</button>
        <button type="button" onclick={() => batch('open')}>{t('services.tools.batch_open_all')}</button>
        <div class="menu-sep" role="separator"></div>
        <button type="button" class="danger" onclick={() => batch('close')}>{t('services.tools.batch_close_all')}</button>
      </div>
    </details>
  {/if}
</div>

{#if !visible.length}
  <div class="empty">
    {#if v.tools.length}
      <EmptyState title={t('services.tools.no_match')} actionLabel={t('services.tools.clear_filters')} onaction={clear} />
    {:else if !v.server.demo && v.server.kind === 'http'}
      <EmptyState title={t('services.tools.empty')} actionLabel={t('services.detail.add_http_tool')} onaction={onadd} />
    {:else if !v.server.demo && v.server.kind === 'mcp'}
      <EmptyState title={t('services.tools.not_synced')} actionLabel={t('services.detail.sync_tools')} onaction={onsync} />
    {:else}
      <EmptyState title={t('services.tools.empty')} />
    {/if}
  </div>
{:else}
  {@render group(writeTools, true, writeLimit, () => (writeLimit += PAGE_SIZE))}
  {@render group(readTools, false, readLimit, () => (readLimit += PAGE_SIZE))}
{/if}

{#snippet group(tools: Tool[], write: boolean, limit: number, onmore: () => void)}
  {#if tools.length}
    {@const openCount = tools.filter((tool) => tool.enabled).length}
    {@const active = write && openCount > 0 && v.server.enabled}
    {@const selectedIdx = selectedId ? tools.findIndex((tool) => tool.id === selectedId) : -1}
    {@const cap = selectedIdx >= limit ? selectedIdx + 1 : limit}
    {@const shown = tools.length > cap ? tools.slice(0, cap) : tools}
    {@const remaining = tools.length - shown.length}
    <section class="group sail-elev-card" class:active>
      <div class="heading">
        <span class="sec-left">
          {#if write}
            <svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M11.5 2.5l2 2L5 13H3v-2l8.5-8.5z" /></svg>
          {/if}
          <span class="sec-title">{t(write ? 'common.write_operation' : 'services.tools.filter_read_only')}</span>
          <span class="sec-count tnum">{t('services.tools.group_open_count', openCount, tools.length)}</span>
          {#if write}<span class="sec-hint">{t('services.tools.write_group_hint')}</span>{/if}
        </span>
        {#if active && !v.server.demo}
          <Button size="sm" onclick={() => batch('write')}>{t('services.tools.close_write')}</Button>
        {/if}
      </div>
      {#each shown as tool (tool.id)}
        <div class="row" class:disabled-svc={!v.server.enabled} class:selected={selectedId === tool.id}>
          <button class="open" type="button" onclick={() => openServiceTool(tool)}>
            <span class="identity">
              <span class="name-line">
                <span class="name mono ellipsis">{tool.name}</span>
                {#if isEdited(tool)}<span class="edited-tag">{t('services.tools.edited_tag')}</span>{/if}
              </span>
              <DescSummary raw={tool.description} emptyFallback={t('services.tools.no_description')} maxLines={1} />
            </span>
            <span class="row-meta">
              {#if hits[tool.id]}<span class="hits tnum">{t('services.tools.hits', hits[tool.id])}</span>{/if}
              <span class="chev" aria-hidden="true">›</span>
            </span>
          </button>
          {#if !v.server.demo}
            <Toggle checked={tool.enabled} label={t('services.tools.toggle', tool.name)} disabled={!v.server.enabled}
              onchange={async (enabled) => { try { await actions.patchTool(v,tool.id,{enabled}) } catch(error){toast(String(error),'danger')} }} />
          {/if}
        </div>
      {/each}
      {#if remaining > 0}
        <div class="more">
          <Button size="sm" onclick={onmore}>{t('ops.load-more', Math.min(PAGE_SIZE, remaining))}</Button>
          <span class="more-meta tnum">{shown.length} / {tools.length}</span>
        </div>
      {/if}
    </section>
  {/if}
{/snippet}

<style>
  .toolbar { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: var(--sail-space-3); }
  .toolbar-left { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sail-space-2); flex: 1 1 280px; min-width: 0; }
  .search { flex: 1 1 180px; min-width: 160px; max-width: 280px; }
  .seg { display: inline-flex; align-items: stretch; height: var(--sail-control-h-md); padding: 3px; gap: 2px; border-radius: var(--sail-radius-sm); background: var(--sail-bg-muted); flex-shrink: 0; }
  .seg-opt {
    display: inline-flex;
    align-items: center;
    padding: 0 var(--sail-space-3);
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-muted);
    white-space: nowrap;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .seg-opt:hover:not(.on) { color: var(--sail-ink-strong); }
  .seg-opt:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .seg-opt.on { background: var(--sail-bg-surface); color: var(--sail-ink-strong); box-shadow: var(--sail-card-shadow); }
  :global(:root[data-theme="dark"]) .seg-opt.on { box-shadow: inset 0 0 0 1px var(--sail-surface-border); }
  .write-dot { display: inline-block; width: 6px; height: 6px; margin-right: var(--sail-space-1_5); border-radius: var(--sail-radius-pill); background: var(--sail-warning-ink); flex-shrink: 0; }
  .status-select.filtered :global(select) { border-color: var(--sail-accent-border); background-color: var(--sail-accent-soft); color: var(--sail-accent); font-weight: var(--sail-weight-medium); }
  details { position: relative; }
  summary {
    display: flex;
    align-items: center;
    height: var(--sail-control-h-md);
    padding: 0 var(--sail-space-3);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    color: var(--sail-ink-body);
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    cursor: pointer;
    list-style: none;
    white-space: nowrap;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  summary:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  summary:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  summary::-webkit-details-marker { display: none; }
  .menu { position: absolute; right: 0; top: calc(100% + var(--sail-space-1)); display: flex; flex-direction: column; z-index: var(--sail-z-dropdown); min-width: 152px; padding: var(--sail-space-1); }
  .menu button {
    padding: var(--sail-space-1_5) var(--sail-space-3);
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: none;
    color: var(--sail-ink-body);
    text-align: left;
    white-space: nowrap;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .menu button:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .menu button:focus-visible { outline: none; background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .menu .danger { color: var(--sail-danger-ink); }
  .menu .danger:hover { background: var(--sail-danger-bg); transition-duration: 0ms; }
  .menu-sep { height: 1px; background: var(--sail-divider); margin: var(--sail-space-1) 0; }

  .group { overflow: hidden; border-radius: var(--sail-radius-lg); background: var(--sail-bg-surface); transition: border-color var(--sail-duration-fast) var(--sail-ease); }
  .group.active { border-color: var(--sail-warning-border); }
  .heading {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-3);
    font-size: var(--sail-text-xs);
    background: var(--sail-bg-subtle);
    border-bottom: 1px solid var(--sail-divider);
    color: var(--sail-ink-body);
    transition:
      background-color var(--sail-duration-fast) var(--sail-ease),
      border-color var(--sail-duration-fast) var(--sail-ease),
      color var(--sail-duration-fast) var(--sail-ease);
  }
  .group.active .heading { background: var(--sail-warning-bg); border-bottom-color: var(--sail-warning-border); color: var(--sail-warning-ink); }
  .sec-left { display: inline-flex; align-items: center; flex-wrap: wrap; gap: var(--sail-space-2); min-width: 0; }
  .sec-title { font-weight: var(--sail-weight-semibold); }
  .sec-count { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); opacity: 0.85; }
  .sec-hint { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-regular); opacity: 0.78; }

  .row { display: flex; align-items: center; gap: var(--sail-space-3); padding-right: var(--sail-space-4); border-top: 1px solid var(--sail-divider); contain: layout style paint; transition: background-color var(--sail-duration-hover-out) var(--sail-ease); }
  .heading + .row { border-top: 0; }
  .row:hover { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .row.selected { background: var(--sail-bg-hover); box-shadow: inset 2px 0 0 var(--sail-accent); }
  .row.disabled-svc { opacity: 0.55; }
  .open { display: flex; flex: 1; min-width: 0; align-items: center; justify-content: space-between; gap: var(--sail-space-3); padding: var(--sail-space-3) 0 var(--sail-space-3) var(--sail-space-4); border: 0; background: transparent; text-align: left; }
  .open:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .identity { display: flex; flex-direction: column; flex: 1; min-width: 0; gap: 2px; }
  .name-line { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; }
  .name { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .edited-tag { flex-shrink: 0; font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-accent); background: var(--sail-accent-soft); padding: 0 var(--sail-space-1_5); border-radius: var(--sail-radius-xs); line-height: 1.5; }
  .row-meta { display: inline-flex; align-items: center; gap: var(--sail-space-3); flex-shrink: 0; }
  .hits { color: var(--sail-ink-faint); font-size: var(--sail-text-xs); white-space: nowrap; }
  .chev { color: var(--sail-ink-faint); font-size: var(--sail-text-sm); opacity: 0; }
  .row:hover .chev { opacity: 1; }
  .more { display: flex; align-items: center; justify-content: center; gap: var(--sail-space-3); padding: var(--sail-space-3) var(--sail-space-4); border-top: 1px solid var(--sail-divider); }
  .more-meta { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
  .empty { padding: var(--sail-space-5); }
</style>
