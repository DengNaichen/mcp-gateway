<script lang="ts">
  import { t } from '$lib/i18n'
  import { Button, DescSummary, EmptyState, SearchField, Segmented, Select, Toggle } from '$lib/sail'
  import { toolHitCounts } from '$lib/mock/tool-hits'
  import { toast } from '$lib/toast.svelte'
  import type { Tool } from '$lib/mock/types'
  import { compareToolNames, openServiceTool } from '../search'
  import { actions, buildView, type View } from './store.svelte'

  let { v, onadd, onsync }: { v: View; onadd: () => void; onsync: () => void } = $props()
  let query = $state('')
  let kind = $state(0)
  let status = $state('all')
  let sort = $state('hits')
  let menu = $state<HTMLDetailsElement>()
  const hits = $derived(toolHitCounts(v.sc))
  const enabled = $derived(v.tools.filter((tool) => tool.enabled))
  const activeWrites = $derived(v.server.enabled && enabled.some((tool) => !tool.read_only))
  const visible = $derived(v.tools.filter((tool) => (
    (kind === 0 || tool.read_only === (kind === 2)) &&
    (status === 'all' || tool.enabled === (status === 'enabled')) &&
    `${tool.name} ${tool.description} ${tool.id}`.toLowerCase().includes(query.trim().toLowerCase())
  )).sort((a, b) => (sort === 'hits' ? (hits[b.id] ?? 0) - (hits[a.id] ?? 0) : 0) || compareToolNames(a, b)))

  function clear() {
    query = ''
    kind = 0
    status = 'all'
  }

  function batch(operation: string) {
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
    if (before.length === after.length && before.every((id) => after.includes(id))) return
    actions.setWhitelist(snapshot, after)
    toast(t(labels[operation]), 'default', {
      label: t('services.tools.undo'),
      run() {
        const current = buildView(snapshot.sc, snapshot.server.id)
        const ids = current?.tools.filter((tool) => tool.enabled).map((tool) => tool.id)
        if (!current || ids?.length !== after.length || ids.some((id) => !after.includes(id))) {
          toast(t('services.tools.undo_conflict'))
          return
        }
        actions.setWhitelist(current, before)
        toast(t('services.tools.undo_done'))
      },
    })
  }
</script>

<svelte:window onclick={(event) => { if (menu && !menu.contains(event.target as Node)) menu.open = false }} />

<div class="toolbar">
  <div class="search"><SearchField bind:value={query} placeholder={t('services.tools.search')} /></div>
  <div class="kinds">
    <Segmented options={[t('common.all'), t('common.write_operation'), t('services.tools.filter_read_only')]} bind:value={kind} />
    {#if activeWrites}<span class="write-dot"></span>{/if}
  </div>
  <Select bind:value={status} label={t('services.tools.status_all')} options={[
    { value: 'all', label: t('services.tools.status_all') },
    { value: 'enabled', label: t('services.tools.filter_enabled', enabled.length) },
    { value: 'disabled', label: t('services.tools.filter_disabled', v.tools.length - enabled.length) },
  ]} />
  <Select bind:value={sort} label={t('services.tools.sort_hits')} options={[
    { value: 'hits', label: t('services.tools.sort_hits') },
    { value: 'name', label: t('services.tools.sort_name') },
  ]} />
  {#if !v.server.demo && v.tools.length}
    <details bind:this={menu}>
      <summary>{t('services.tools.bulk')} ▾</summary>
      <div class="menu sail-modal-surface">
        <button type="button" onclick={() => batch('read')}>{t('services.tools.batch_read_only')}</button>
        <button type="button" onclick={() => batch('open')}>{t('services.tools.batch_open_all')}</button>
        <button type="button" onclick={() => batch('close')}>{t('services.tools.batch_close_all')}</button>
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
  {@render group(visible.filter((tool) => !tool.read_only), true)}
  {@render group(visible.filter((tool) => tool.read_only), false)}
{/if}

{#snippet group(tools: Tool[], write: boolean)}
  {#if tools.length}
    {@const active = write && activeWrites}
    <section class="group" class:active>
      <div class="heading">
        <strong>{t(write ? 'common.write_operation' : 'services.tools.filter_read_only')}</strong>
        <span>{tools.length}</span>
        {#if active && !v.server.demo}
          <Button size="sm" onclick={() => batch('write')}>{t('services.tools.close_write')}</Button>
        {/if}
      </div>
      {#each tools as tool (tool.id)}
        <div class="row">
          <button class="open" type="button" onclick={() => openServiceTool(tool)}>
            <span class="identity">
              <span class="name mono ellipsis">{tool.name}</span>
              <DescSummary raw={tool.description} emptyFallback={t('services.tools.no_description')} maxLines={1} />
            </span>
            {#if hits[tool.id]}<span class="hits tnum">{t('services.tools.hits', hits[tool.id])}</span>{/if}
          </button>
          {#if !v.server.demo}
            <Toggle checked={tool.enabled} label={t('services.tools.toggle', tool.name)}
              onchange={(checked) => actions.patchTool(v, tool.id, { enabled: checked })} />
          {/if}
        </div>
      {/each}
    </section>
  {/if}
{/snippet}

<style>
  .toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
  .search { flex: 1 1 140px; min-width: 140px; }
  .kinds { position: relative; }
  .kinds:has(.write-dot) :global(.opt:nth-child(2)) { padding-left: 20px; }
  .kinds:has(.write-dot) :global(.opt:nth-child(2))::before { content: ''; display: inline-block; width: 6px; height: 6px; margin: 0 5px 1px -10px; border-radius: 50%; background: var(--sail-warning-ink); }
  details { position: relative; }
  summary { display: flex; align-items: center; height: 32px; padding: 0 10px; border: 1px solid var(--sail-border); border-radius: 6px; background: var(--sail-bg-control); color: var(--sail-ink-body); font-size: 12.5px; cursor: pointer; list-style: none; }
  summary::-webkit-details-marker { display: none; }
  .menu { position: absolute; right: 0; top: calc(100% + 4px); display: flex; flex-direction: column; z-index: 10; min-width: 135px; padding: 4px; }
  .menu button { padding: 7px 10px; border: 0; border-radius: 5px; background: none; color: var(--sail-ink-body); text-align: left; white-space: nowrap; }
  .menu button:hover { background: var(--sail-bg-hover); }
  .group { overflow: hidden; border: 1px solid var(--sail-border); border-radius: 9px; background: var(--sail-bg-surface); }
  .group.active { border-color: var(--sail-warning-border); }
  .heading { display: flex; align-items: center; gap: 8px; padding: 8px 14px; border-bottom: 1px solid var(--sail-border); background: var(--sail-bg-subtle); color: var(--sail-ink-body); font-size: 12.5px; }
  .active .heading { background: var(--sail-warning-bg); color: var(--sail-warning-ink); border-color: var(--sail-warning-border); }
  .heading span { flex: 1; font-size: 11.5px; color: var(--sail-ink-muted); }
  .row { display: flex; align-items: center; gap: 12px; padding-right: 14px; }
  .row:not(:last-child) { border-bottom: 1px solid var(--sail-divider); }
  .row:hover { background: var(--sail-bg-hover); }
  .open { display: flex; align-items: center; flex: 1; min-width: 0; gap: 10px; padding: 9px 0 9px 14px; border: 0; background: transparent; text-align: left; }
  .identity { display: flex; flex-direction: column; flex: 1; min-width: 0; gap: 3px; }
  .name { color: var(--sail-ink-strong); font-size: 13px; font-weight: 600; }
  .hits { color: var(--sail-ink-muted); font-size: 12px; }
  .empty { padding: 20px; }
</style>
