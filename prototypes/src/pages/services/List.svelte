<script lang="ts">
  // Services list (cmd/gateway-desktop/internal/services/services_list.go):
  // header (title, 已接入/市场 tabs, summary, add split button), triaged service
  // card, demo services, skill allowlist; market tab swaps the body.
  import { t } from '$lib/i18n'
  import { Button, EmptyState, FlushCard, GroupHeader, Segmented } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
  import AddServiceModal from './add/AddServiceModal.svelte'
  import { TAB_CLI, applyGHPreset, openAdd, pending } from './add/state.svelte'
  import Market from './add/market/Market.svelte'
  import ToolSearchRows from './ToolSearchRows.svelte'
  import { searchRegistry } from './search'
  import DemoCard from './list/DemoCard.svelte'
  import ServiceRow from './list/ServiceRow.svelte'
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
        <button class="more-btn" type="button" aria-label={t('services.action.more_add')} aria-haspopup="menu" aria-expanded={menuOpen} onclick={() => (menuOpen = !menuOpen)}>▾</button>
        {#if menuOpen}
          <div class="menu sail-modal-surface" role="menu">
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
  <label class="global-search">
    <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" /></svg>
    <input type="text" bind:value={ls.query} placeholder={t('services.search.placeholder')} />
    {#if searching}
      <button type="button" class="clear" aria-label={t('common.reset')} onclick={() => (ls.query = '')}>×</button>
    {:else}
      <span class="search-hint mono">{t('services.search.cross_service_hint')}</span>
    {/if}
  </label>

  {#if hasSecondaryToolbar}
    <div class="toolbar">
      <Segmented options={filterLabels(data.bucketCounts)} bind:value={ls.filter} />
      <div class="tools">
        {#if data.probeTargets.length > 1}
          <Button size="sm" disabled={ls.bulkBusy || ls.busy} onclick={() => probeAll(s, data.probeTargets)}>
            {ls.bulkBusy ? t('common.testing') : t('services.action.test_all', data.probeTargets.length)}
          </Button>
        {/if}
        {#if resetVisible}<Button size="sm" onclick={resetFilters}>{t('common.reset')}</Button>{/if}
      </div>
    </div>
  {/if}
  {#if !searching || filtered.length > 0}
    {#if searching}<span class="result-label">{t('services.search.matched_services', filtered.length)}</span>{/if}
    <FlushCard>
      {#if data.rows.length === 0}
        <div class="pad20">
          <EmptyState title={t('services.empty.title')} actionLabel={t('services.action.add')} onaction={() => openAdd(0)} />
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
          <ServiceRow {row} noDivider={idx === filtered.length - 1 || (multiGroup && filtered[idx + 1].bucket !== row.bucket)} />
        {/each}
      {/if}
    </FlushCard>
  {/if}
  {#if searching}
    {#if matches.length}
      <span class="result-label">{t('services.search.matched_tools', matches.length)}</span>
      <FlushCard><ToolSearchRows results={matches} /></FlushCard>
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
  .header { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 16px; }
  .left { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: 12px; }
  .title { margin: 0; font-size: 22px; font-weight: 700; letter-spacing: -0.2px; color: var(--sail-ink-strong); white-space: nowrap; }
  .sum { font-size: 12.5px; color: var(--sail-ink-muted); white-space: nowrap; }
  .right { display: flex; align-items: center; flex-shrink: 0; gap: 8px; }
  .split { display: flex; align-items: center; gap: 2px; flex-shrink: 0; }
  .more { position: relative; }
  .more-btn { display: inline-flex; align-items: center; justify-content: center; height: 32px; padding: 0 8px; border: 1px solid var(--sail-surface-border); border-radius: 6px; background: var(--sail-bg-control); color: var(--sail-ink-body); box-shadow: var(--sail-control-shadow); font-size: 12.5px; font-weight: 500; }
  .more-btn:hover { background: var(--sail-bg-hover); }
  .menu { position: absolute; top: calc(100% + 4px); right: 0; z-index: 50; display: flex; flex-direction: column; min-width: 200px; padding: 4px; }
  .menu button { padding: 7px 10px; border: 0; border-radius: 5px; background: transparent; text-align: left; font-size: 12.5px; color: var(--sail-ink-body); white-space: nowrap; }
  .menu button:hover { background: var(--sail-bg-hover); }
  .global-search { display: flex; align-items: center; width: 100%; height: 38px; padding: 0 12px; gap: 9px; border-radius: 8px; border: 1px solid var(--sail-border); background: var(--sail-bg-surface); box-shadow: var(--sail-card-shadow); color: var(--sail-ink-faint); }
  .global-search:focus-within { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  .global-search svg { flex-shrink: 0; }
  .global-search input { flex: 1 1 0; min-width: 0; height: 100%; border: 0; outline: none; background: transparent; font-size: 13.5px; color: var(--sail-ink-strong); }
  .global-search input::placeholder { color: var(--sail-ink-faint); }
  .search-hint { flex-shrink: 0; padding: 1px 6px; border-radius: 4px; background: var(--sail-bg-subtle); border: 1px solid var(--sail-border); font-size: 11px; color: var(--sail-ink-faint); white-space: nowrap; }
  .clear { display: inline-flex; align-items: center; justify-content: center; width: 20px; height: 20px; border: 0; border-radius: 4px; background: transparent; color: var(--sail-ink-muted); font-size: 14px; }
  .clear:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .pad20 { width: 100%; padding: 20px; }
  .toolbar { display: flex; align-items: center; justify-content: space-between; width: 100%; flex-wrap: wrap; gap: 10px; }
  .tools { display: flex; align-items: center; justify-content: flex-end; flex: 1 1 0; min-width: 0; gap: 8px; }
  .result-label { font-size: 12px; font-weight: 600; color: var(--sail-ink-muted); }
</style>
