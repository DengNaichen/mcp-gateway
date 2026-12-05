<script lang="ts">
  // Services list (cmd/gateway-desktop/internal/services/services_list.go):
  // header (title, 已接入/市场 tabs, summary, add split button), triaged service
  // card, demo services, skill allowlist; market tab swaps the body.
  import { route } from '$lib/router.svelte'
  import { t } from '$lib/i18n'
  import { Button, EmptyState, FlushCard, GroupHeader, QuietStatus, SearchField, Segmented } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
  import AddServiceModal from './add/AddServiceModal.svelte'
  import { TAB_CLI, applyGHPreset, openAdd, pending } from './add/state.svelte'
  import Market from './add/market/Market.svelte'
  import { fetchMarket, mk } from './add/market/state.svelte'
  import DemoCard from './list/DemoCard.svelte'
  import ServiceRow from './list/ServiceRow.svelte'
  import Skills from './list/Skills.svelte'
  import Toast from './list/Toast.svelte'
  import { bucketLabel } from './readiness'
  import {
    buildListData, emptyTitle, filterLabels, filterRows, ls, probeAll, resetFilters,
  } from './list/model.svelte'

  const s = $derived(scenario())
  const data = $derived(buildListData(s))
  const filtered = $derived(filterRows(data.rows, ls.filter, ls.query))
  const showGroups = $derived(ls.filter === 0)
  const attention = $derived(data.bucketCounts[0])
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
      {#if attention > 0}<span class="attn">{t('services.summary.attention', attention)}</span>{/if}
      <span class="sum tnum">{t('services.summary.ready', data.bucketCounts[2], data.enabledCount, data.rows.length)}</span>
    {:else}
      <QuietStatus label={t('services.summary.market_hint')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-muted)" />
    {/if}
  </div>
  <div class="right">
    {#if ls.subtab === 1}
      <Button size="sm" disabled={mk.loading} onclick={() => fetchMarket(s, mk.registryQuery)}>{t('common.refresh')}</Button>
    {/if}
    <div class="split">
      <Button variant="primary" size="sm" onclick={() => openAdd(0)}>{t('services.action.add')}</Button>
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
  <FlushCard>
    {#if data.rows.length === 0}
      <div class="pad20">
        <EmptyState title={t('services.empty.title')} actionLabel={t('services.action.add')} onaction={() => openAdd(0)} />
      </div>
    {:else}
      <div class="toolbar">
        <Segmented options={filterLabels(data.bucketCounts)} bind:value={ls.filter} />
        <div class="tools">
          {#if data.probeTargets.length > 1}
            <Button disabled={ls.bulkBusy || ls.busy} onclick={() => probeAll(s, data.probeTargets)}>
              {ls.bulkBusy ? t('common.testing') : t('services.action.test_all', data.probeTargets.length)}
            </Button>
          {/if}
          <div class="search"><SearchField bind:value={ls.query} placeholder={t('services.search.placeholder')} /></div>
          {#if resetVisible}<Button onclick={resetFilters}>{t('common.reset')}</Button>{/if}
        </div>
      </div>

      {#if filtered.length === 0}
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
    {/if}
  </FlushCard>

  {#if data.demoServers.length > 0}
    <DemoCard demoServers={data.demoServers} toolsByServer={data.demoTools} />
  {/if}
  <Skills />
{/if}

<AddServiceModal />
<Toast />

<style>
  .header { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 16px; }
  .left { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: 12px; }
  .title { margin: 0; font-size: 21px; font-weight: 700; letter-spacing: -0.2px; color: var(--sail-ink-strong); white-space: nowrap; }
  .attn { font-size: 12.5px; font-weight: 600; color: var(--sail-danger-ink); white-space: nowrap; }
  .sum { font-size: 12.5px; color: var(--sail-ink-muted); white-space: nowrap; }
  .right { display: flex; align-items: center; flex-shrink: 0; gap: 8px; }
  .split { display: flex; align-items: center; gap: 1px; flex-shrink: 0; }
  .split :global(.btn) { border-top-right-radius: 0; border-bottom-right-radius: 0; }
  .more { position: relative; }
  .more-btn { display: inline-flex; align-items: center; justify-content: center; height: 32px; padding: 0 8px; border: 0; border-radius: 0 6px 6px 0; background: var(--sail-accent); color: var(--sail-on-accent); font-size: 12.5px; font-weight: 500; }
  .more-btn:hover { background: var(--sail-accent-hover); }
  .menu { position: absolute; top: calc(100% + 4px); right: 0; z-index: 50; display: flex; flex-direction: column; min-width: 200px; padding: 4px; }
  .menu button { padding: 7px 10px; border: 0; border-radius: 5px; background: transparent; text-align: left; font-size: 12.5px; color: var(--sail-ink-body); white-space: nowrap; }
  .menu button:hover { background: var(--sail-bg-hover); }
  .pad20 { width: 100%; padding: 20px; }
  .toolbar { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 12px 20px; gap: 10px; border-bottom: 1px solid var(--sail-divider); }
  .tools { display: flex; align-items: center; justify-content: flex-end; flex: 1 1 0; min-width: 0; gap: 8px; }
  .search { width: 240px; flex-shrink: 0; }
</style>
