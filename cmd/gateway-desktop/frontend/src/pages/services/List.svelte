<script lang="ts">

  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button, EmptyState, FlushCard, GroupHeader, SearchField, Segmented } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { scenario } from '$data/scenario.svelte'
  import AddServiceModal from './add/AddServiceModal.svelte'
  import { TAB_CLI, applyGHPreset, openAdd, pending } from './add/state.svelte'
  import Market from './add/market/Market.svelte'
  import { ToolSearchRows } from '@mcp-gateway/ui/views/services'
  import { searchRegistry, openServiceTool } from './search'
  import DemoCard from './list/DemoCard.svelte'
  import RegistryRow from './list/RegistryRow.svelte'
  import Skills from './list/Skills.svelte'
  import { bucketLabel, TRIAGE_READY } from './readiness'
  import {
    buildListData, emptyTitle, filterLabels, filterRows, ls, probeAll, resetFilters,
  } from './list/model.svelte'

  const s = $derived(scenario())
  const data = $derived(buildListData(s))
  const filtered = $derived(filterRows(data.rows, ls.filter, ls.query))
  const showGroups = $derived(ls.filter === 0)
  const searching = $derived(ls.query.trim() !== '')
  const matches = $derived(searching ? searchRegistry(s, ls.query).tools : [])
  const total = $derived(data.rows.reduce((count, row) => count + row.eff.tools.length, 0))
  const enabled = $derived(data.rows.reduce((count, row) => count + row.eff.tools.filter((tool) => tool.enabled).length, 0))
  const resetVisible = $derived(ls.query.trim() !== '' || ls.filter !== 0)
  const hasMultipleBuckets = $derived(data.rows.length > 0 && data.bucketCounts[TRIAGE_READY] < data.rows.length)
  const hasSecondaryToolbar = $derived(!searching && (hasMultipleBuckets || ls.filter !== 0))
  let menuOpen = $state(false)

  // Cross-page trigger (ConsumePendingAddService).
  $effect(() => {
    if (pending.addService) {
      pending.addService = false
      openAdd(0)
    }
  })

  function pick(fn: () => void) {
    menuOpen = false
    fn()
  }
</script>

<svelte:window onclick={() => (menuOpen = false)} />

<div class="header">
  <div class="left">
    <h1 class="title">{t('services.page.title')}</h1>
    <Segmented options={[t('common.connected'), t('services.tab.market')]} bind:value={ls.subtab} />
    {#if ls.subtab === 0}
      <span class="sum tnum">{t('services.summary.installed', data.rows.length, enabled, total)}</span>
    {:else}
      <span class="sum">{t('services.summary.market_hint')}</span>
    {/if}
  </div>
  <div class="right">
    <div class="split">
      <Button onclick={() => openAdd(0)}>{t('services.action.add')}</Button>
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="more" onclick={(e) => e.stopPropagation()}>
        <button class="more-btn sail-elev-control" type="button" aria-label={t('services.action.more_add')} aria-haspopup="menu" aria-expanded={menuOpen} onclick={() => (menuOpen = !menuOpen)}>▾</button>
        {#if menuOpen}
          <div class="menu sail-popover-surface" role="menu">
            <button role="menuitem" onclick={() => pick(() => openAdd(0))}>{t('services.add.menu.manual')}</button>
            <button role="menuitem" onclick={() => pick(() => openAdd(3))}>{t('services.add.menu.paste_json')}</button>
            <button role="menuitem" onclick={() => pick(() => openAdd(2))}>{t('services.add.menu.openapi')}</button>
            <button role="menuitem" onclick={() => pick(() => { openAdd(TAB_CLI); applyGHPreset() })}>{t('services.add.menu.gh_cli')}</button>
            {#if ls.subtab === 0}
              <button role="menuitem" onclick={() => pick(() => (ls.subtab = 1))}>{t('services.add.menu.market')}</button>
            {/if}
          </div>
        {/if}
      </div>
    </div>
  </div>
</div>

{#if ls.subtab === 1}
  <Market />
{:else}
  {#if data.rows.length > 0 || searching}
    <SearchField size="lg" clearable clearLabel={t('common.reset')} bind:value={ls.query} placeholder={t('services.search.placeholder')}>
      {#snippet right()}
        {#if !searching}
          <span class="search-hint mono">{t('services.search.cross_service_hint')}</span>
        {/if}
      {/snippet}
    </SearchField>
  {/if}

  {#if hasSecondaryToolbar}
    <div class="toolbar">
      <Segmented options={filterLabels(data.bucketCounts)} bind:value={ls.filter} />
      <div class="tools">
        {#if data.probeTargets.length > 1}
          <Button size="sm" loading={ls.busyKey === 'bulk'} disabled={ls.busyKey !== '' && ls.busyKey !== 'bulk'} onclick={() => probeAll(s, data.probeTargets)}>
            {ls.busyKey === 'bulk' ? t('common.testing') : t('services.action.test_all', data.probeTargets.length)}
          </Button>
        {/if}
        {#if resetVisible}<Button size="sm" onclick={resetFilters}>{t('common.reset')}</Button>{/if}
      </div>
    </div>
  {/if}
  {#if !searching || filtered.length > 0}
    {#if searching}<span class="result-label tnum">{t('services.search.matched_services', filtered.length)}</span>{/if}
    <FlushCard>
      {#if data.rows.length === 0}
        <div class="pad20">
          <EmptyState
            title={t('services.empty.title')}
            actionLabel={t('services.empty.browse_market')}
            onaction={() => (ls.subtab = 1)}
            secondaryLabel={t('services.empty.custom_connect')}
            onsecondary={() => openAdd(0)}
          />
        </div>
      {:else if filtered.length === 0}
        <div class="pad20">
          <EmptyState title={emptyTitle(ls.filter, ls.query)} actionLabel={t('services.list.view_all')} onaction={resetFilters} />
        </div>
      {:else}
        {@const multiGroup = showGroups && hasMultipleBuckets}
        {#each filtered as row, idx (row.server.id)}
          {#if multiGroup && (idx === 0 || filtered[idx - 1].bucket !== row.bucket)}
            <GroupHeader label={bucketLabel(row.bucket)} count={data.bucketCounts[row.bucket]} padX={16} first={idx === 0} />
          {/if}
          <RegistryRow {row} noDivider={idx === filtered.length - 1 || (multiGroup && filtered[idx + 1].bucket !== row.bucket)} />
        {/each}
      {/if}
    </FlushCard>
  {/if}
  {#if searching}
    {#if matches.length}
      <span class="result-label tnum">{t('services.search.matched_tools', matches.length)}</span>
      <FlushCard><ToolSearchRows results={matches} onselect={openServiceTool} resetKey={ls.query.trim()} /></FlushCard>
    {:else if !filtered.length}
      <EmptyState title={t('services.search.no_match')} />
    {/if}
  {:else}
    {#if data.demoServers.length > 0}
      <DemoCard demoServers={data.demoServers} toolsByServer={data.demoTools} />
    {/if}
    <Skills />
  {/if}
{/if}

<AddServiceModal />

<style>
  .header { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-4); }
  .left { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: var(--sail-space-3); }
  .title {
    margin: 0;
    font-family: var(--sail-font-display);
    font-size: var(--sail-text-xl);
    font-weight: var(--sail-weight-semibold);
    line-height: var(--sail-leading-tight);
    letter-spacing: var(--sail-tracking-display);
    color: var(--sail-ink-strong);
    white-space: nowrap;
  }
  .sum { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .right { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-2); }
  .split { display: flex; align-items: center; gap: 2px; flex-shrink: 0; }
  .more { position: relative; }
  .more-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    height: var(--sail-control-h-md);
    padding: 0 var(--sail-space-2);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    color: var(--sail-ink-body);
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .more-btn:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .more-btn:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .menu { position: absolute; top: calc(100% + var(--sail-space-1)); right: 0; z-index: var(--sail-z-dropdown); display: flex; flex-direction: column; min-width: 200px; padding: var(--sail-space-1); }
  .menu button {
    padding: var(--sail-space-1_5) var(--sail-space-3);
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: transparent;
    text-align: left;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-body);
    white-space: nowrap;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .menu button:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .menu button:focus-visible { outline: none; background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .search-hint {
    flex-shrink: 0;
    padding: 2px var(--sail-space-1_5);
    border-radius: var(--sail-radius-xs);
    background: var(--sail-bg-subtle);
    border: 1px solid var(--sail-border);
    font-size: var(--sail-text-2xs);
    line-height: var(--sail-leading-none);
    color: var(--sail-ink-faint);
    white-space: nowrap;
  }
  .pad20 { width: 100%; padding: var(--sail-space-5); }
  .toolbar { display: flex; align-items: center; justify-content: space-between; width: 100%; flex-wrap: wrap; gap: var(--sail-space-3); }
  .tools { display: flex; align-items: center; justify-content: flex-end; flex: 1 1 0; min-width: 0; gap: var(--sail-space-2); }
  .result-label { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); }
</style>
