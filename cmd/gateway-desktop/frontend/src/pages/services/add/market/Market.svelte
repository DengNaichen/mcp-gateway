<script lang="ts">
  // Market sub-panel: clean full-width search,
  // orthogonal All / Cloud SaaS / Local filters, and clean 2-layer market cards.
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { AlertBox, Button, Card, EmptyState, QuietStatus, SearchField, Segmented, Spinner } from '@mcp-gateway/ui/sail'
  import { scenario } from '$data/scenario.svelte'
  import InstallModal from './InstallModal.svelte'
  import MarketCard from './MarketCard.svelte'
  import { fetchMarket, isInstalled, matchesFilter, matchesLocalQuery, mk } from './state.svelte'

  $effect(() => {
    const s = scenario()
    if (!mk.loading && (!mk.loaded || mk.loadedFor !== s)) void fetchMarket(s, mk.registryQuery)
  })

  const vm = $derived.by(() => {
    const s = scenario()
    const q = mk.query.trim().toLowerCase()
    const featured = [] as typeof mk.items
    const registry = [] as typeof mk.items
    for (const raw of mk.items) {
      const item = { ...raw, installed: isInstalled(s, raw) }
      if (!matchesFilter(item, mk.filter)) continue
      if (q && !matchesLocalQuery(item, q)) continue
      ;(item.featured ? featured : registry).push(item)
    }
    return { featured, registry }
  })

  const filters = ['all', 'http', 'stdio'] as const
  const qTrim = $derived(mk.query.trim())
  const registryCta = $derived(qTrim !== '' && qTrim !== mk.registryQuery)

  function onInput() {
    if (!mk.query.trim() && mk.registryQuery !== '') void fetchMarket(scenario(), '')
  }
  function onKey(e: KeyboardEvent) {
    if (e.key === 'Enter' && qTrim) void fetchMarket(scenario(), qTrim)
  }
</script>

<SearchField size="lg" bind:value={mk.query} placeholder={t('market.search.placeholder')} oninput={onInput} onkeydown={onKey}>
  {#snippet right()}
    {#if qTrim}
      <Button size="sm" disabled={mk.loading} onclick={() => fetchMarket(scenario(), qTrim)}>
        {mk.loading && mk.registryQuery !== '' ? t('common.searching') : t('market.search.registry')}
      </Button>
    {/if}
  {/snippet}
</SearchField>

<div class="filters">
  <Segmented options={[t('common.all'), t('market.filter.cloud'), t('market.filter.local')]}
    value={filters.indexOf(mk.filter)} onchange={(index) => (mk.filter = filters[index])} />
  {#if mk.loading && mk.items.length > 0}<Spinner size={13} label={t('common.searching')} />{/if}
</div>

{#if mk.fetchErr}
  <AlertBox
    tone="danger"
    title={t('market.error.load')}
    detail={mk.fetchErr}
    actionLabel={t('common.retry')}
    actionDisabled={mk.loading}
    onaction={() => void fetchMarket(scenario(), mk.registryQuery)}
  />
{/if}
{#if mk.registryErr}<AlertBox tone="warning" title={t('market.warning.registry_down')} detail={mk.registryErr} />{/if}

{#if mk.loading && vm.featured.length === 0 && vm.registry.length === 0}
  <Card><QuietStatus label={t('market.loading')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-ink-muted)" /></Card>
{:else if !mk.loading && vm.featured.length === 0 && vm.registry.length === 0}
  {#if mk.fetchErr}
    <EmptyState
      title={t('market.error.load')}
      description={mk.fetchErr}
      actionLabel={t('common.retry')}
      onaction={() => void fetchMarket(scenario(), mk.registryQuery)}
    />
  {:else}
    <EmptyState
      title={t('market.empty.title')}
      description={t('market.empty.subtitle')}
      actionLabel={registryCta ? t('market.search.registry_cta') : ''}
      onaction={() => void fetchMarket(scenario(), qTrim)}
    />
  {/if}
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
  .filters { display: flex; align-items: center; width: 100%; gap: var(--sail-space-2); }
  .grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--sail-space-3); width: 100%; align-items: stretch; }
  @media (max-width: 1040px) { .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  .section { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-3); }
  .sec-head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .sec-title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-body); }
  .sec-host { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); }
</style>
