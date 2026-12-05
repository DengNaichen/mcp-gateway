<script lang="ts">
  // Services list (cmd/gateway-desktop/internal/services/services_list.go):
  // header (title, 已接入/市场 tabs, summary, add split button), triaged service
  // card, demo services, skill allowlist; market tab swaps the body.
  import { t } from '$lib/i18n'
  import { Button, EmptyState, FlushCard, GroupHeader, SearchField, Segmented } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
  import AddServiceModal from './add/AddServiceModal.svelte'
  import { TAB_CLI, applyGHPreset, openAdd, pending } from './add/state.svelte'
  import Market from './add/market/Market.svelte'
  import ToolSearchRows from './ToolSearchRows.svelte'
  import { searchRegistry } from './search'
  import DemoCard from './list/DemoCard.svelte'
  import ServiceRow from './list/ServiceRow.svelte'
  import Skills from './list/Skills.svelte'
  import { bucketLabel } from './readiness'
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
  <div class="toolbar">
    <div class="search"><SearchField bind:value={ls.query} placeholder={t('services.search.placeholder')} /></div>
    <Segmented options={filterLabels(data.bucketCounts)} bind:value={ls.filter} />
    <div class="tools">
      {#if data.probeTargets.length > 1}
        <Button disabled={ls.bulkBusy || ls.busy} onclick={() => probeAll(s, data.probeTargets)}>
          {ls.bulkBusy ? t('common.testing') : t('services.action.test_all', data.probeTargets.length)}
        </Button>
      {/if}
      {#if resetVisible}<Button onclick={resetFilters}>{t('common.reset')}</Button>{/if}
    </div>
  </div>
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
        {#each filtered as row, idx (row.server.id)}
          {#if showGroups && (idx === 0 || filtered[idx - 1].bucket !== row.bucket)}
            <GroupHeader label={bucketLabel(row.bucket)} count={data.bucketCounts[row.bucket]} padX={20} first={idx === 0} />
          {/if}
          <ServiceRow {row} noDivider={idx === filtered.length - 1 || (showGroups && filtered[idx + 1].bucket !== row.bucket)} />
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
  .title { margin: 0; font-size: 21px; font-weight: 700; letter-spacing: -0.2px; color: var(--sail-ink-strong); white-space: nowrap; }
  .sum { font-size: 12.5px; color: var(--sail-ink-muted); white-space: nowrap; }
  .right { display: flex; align-items: center; flex-shrink: 0; gap: 8px; }
  .split { display: flex; align-items: center; gap: 2px; flex-shrink: 0; }
  .more { position: relative; }
  .more-btn { display: inline-flex; align-items: center; justify-content: center; height: 32px; padding: 0 8px; border: 1px solid var(--sail-surface-border); border-radius: 6px; background: var(--sail-bg-control); color: var(--sail-ink-body); box-shadow: var(--sail-control-shadow); font-size: 12.5px; font-weight: 500; }
  .more-btn:hover { background: var(--sail-bg-hover); }
  .menu { position: absolute; top: calc(100% + 4px); right: 0; z-index: 50; display: flex; flex-direction: column; min-width: 200px; padding: 4px; }
  .menu button { padding: 7px 10px; border: 0; border-radius: 5px; background: transparent; text-align: left; font-size: 12.5px; color: var(--sail-ink-body); white-space: nowrap; }
  .menu button:hover { background: var(--sail-bg-hover); }
  .pad20 { width: 100%; padding: 20px; }
  .toolbar { display: flex; align-items: center; justify-content: space-between; width: 100%; flex-wrap: wrap; gap: 10px; }
  .tools { display: flex; align-items: center; justify-content: flex-end; flex: 1 1 0; min-width: 0; gap: 8px; }
  .search { flex: 1 1 220px; min-width: 220px; }
  .result-label { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
</style>
