<script lang="ts">
  // RenderMarketContent: search bar, filter pills, featured grid, registry results.
  import { t } from '$lib/i18n'
  import { AlertBox, Button, Card, EmptyState, QuietStatus, TextInput } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
  import InstallModal from './InstallModal.svelte'
  import MarketCard from './MarketCard.svelte'
  import { fetchMarket, isInstalled, matchesFilter, matchesLocalQuery, mk, type MarketFilter } from './state.svelte'

  $effect(() => {
    const s = scenario()
    if (!mk.loading && (!mk.loaded || mk.loadedFor !== s)) void fetchMarket(s, mk.registryQuery)
  })

  const vm = $derived.by(() => {
    const s = scenario()
    const q = mk.query.trim().toLowerCase()
    const featured = [] as typeof mk.items
    const registry = [] as typeof mk.items
    let installedCount = 0
    for (const raw of mk.items) {
      const item = { ...raw, installed: isInstalled(s, raw) }
      if (item.installed) installedCount++
      if (!matchesFilter(item, mk.filter)) continue
      if (q && !matchesLocalQuery(item, q)) continue
      ;(item.featured ? featured : registry).push(item)
    }
    return { installedCount, featured, registry }
  })

  const filters = $derived<[MarketFilter, string][]>([
    ['all', t('common.all')],
    ['http', t('market.filter.cloud')],
    ['stdio', t('market.filter.local')],
    ['installed', t('market.filter.installed', vm.installedCount)],
  ])
  const qTrim = $derived(mk.query.trim())
  const registryCta = $derived(qTrim !== '' && qTrim !== mk.registryQuery)

  function onInput() {
    if (!mk.query.trim() && mk.registryQuery !== '') void fetchMarket(scenario(), '')
  }
  function onKey(e: KeyboardEvent) {
    if (e.key === 'Enter') void fetchMarket(scenario(), mk.query.trim())
  }
</script>

<div class="search">
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="grow" onkeydown={onKey}>
    <TextInput bind:value={mk.query} placeholder={t('market.search.placeholder')} oninput={onInput} />
  </div>
  <Button disabled={mk.loading} onclick={() => fetchMarket(scenario(), mk.query.trim())}>
    {mk.loading && mk.registryQuery !== '' ? t('common.searching') : t('market.search.registry')}
  </Button>
</div>

<div class="filters">
  {#each filters as [id, label] (id)}
    <Button size="sm" variant={mk.filter === id ? 'primary' : 'secondary'} onclick={() => (mk.filter = id)}>{label}</Button>
  {/each}
</div>

{#if mk.fetchErr}<AlertBox tone="danger" title={t('market.error.load')} detail={mk.fetchErr} />{/if}
{#if mk.registryErr}<AlertBox tone="warning" title={t('market.warning.registry_down')} detail={mk.registryErr} />{/if}

{#if mk.loading && mk.items.length === 0}
  <Card><QuietStatus label={t('market.loading')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-ink-muted)" /></Card>
{:else if vm.featured.length === 0 && vm.registry.length === 0}
  <EmptyState
    title={t('market.empty.title')}
    description={t('market.empty.subtitle')}
    actionLabel={registryCta ? t('market.search.registry_cta') : ''}
    onaction={() => fetchMarket(scenario(), qTrim)}
  />
{:else}
  {#if vm.featured.length > 0}
    <div class="grid">{#each vm.featured as item (item.id)}<MarketCard {item} />{/each}</div>
  {/if}
  {#if vm.registry.length > 0}
    <div class="section">
      <div class="sec-head">
        <span class="sec-title">{t('market.section.registry_results')}</span>
        <span class="sec-host mono">registry.modelcontextprotocol.io</span>
      </div>
      <div class="grid">{#each vm.registry as item (item.id)}<MarketCard {item} />{/each}</div>
    </div>
  {/if}
{/if}

<InstallModal />

<style>
  .search { display: flex; align-items: center; width: 100%; gap: 10px; }
  .grow { flex: 1 1 0; min-width: 0; }
  .filters { display: flex; align-items: center; width: 100%; gap: 8px; }
  .grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px; width: 100%; align-items: stretch; }
  @media (max-width: 1040px) { .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  .section { display: flex; flex-direction: column; width: 100%; gap: 10px; }
  .sec-head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .sec-title { font-size: 13px; font-weight: 600; color: var(--sail-ink-body); }
  .sec-host { font-size: 11.5px; color: var(--sail-ink-muted); }
</style>
