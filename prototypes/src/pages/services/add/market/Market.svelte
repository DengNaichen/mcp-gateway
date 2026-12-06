<script lang="ts">
  // Market sub-panel aligned with service-detail.html: clean full-width search,
  // orthogonal All / Cloud SaaS / Local filters, and clean 2-layer market cards.
  import { t } from '$lib/i18n'
  import { AlertBox, Button, Card, EmptyState, QuietStatus, Segmented } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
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

<label class="market-search">
  <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" /></svg>
  <input
    type="text"
    bind:value={mk.query}
    placeholder={t('market.search.placeholder')}
    oninput={onInput}
    onkeydown={onKey}
  />
  {#if qTrim}
    <Button size="sm" disabled={mk.loading} onclick={() => fetchMarket(scenario(), qTrim)}>
      {mk.loading && mk.registryQuery !== '' ? t('common.searching') : t('market.search.registry')}
    </Button>
  {/if}
</label>

<div class="filters">
  <Segmented options={[t('common.all'), t('market.filter.cloud'), t('market.filter.local')]}
    value={filters.indexOf(mk.filter)} onchange={(index) => (mk.filter = filters[index])} />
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
  .market-search { display: flex; align-items: center; width: 100%; height: 38px; padding: 0 6px 0 12px; gap: 9px; border-radius: 8px; border: 1px solid var(--sail-border); background: var(--sail-bg-surface); box-shadow: var(--sail-card-shadow); color: var(--sail-ink-faint); }
  .market-search:focus-within { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  .market-search svg { flex-shrink: 0; }
  .market-search input { flex: 1 1 0; min-width: 0; height: 100%; border: 0; outline: none; background: transparent; font-size: 13.5px; color: var(--sail-ink-strong); }
  .market-search input::placeholder { color: var(--sail-ink-faint); }
  .filters { display: flex; align-items: center; width: 100%; gap: 8px; }
  .grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; width: 100%; align-items: stretch; }
  @media (max-width: 1040px) { .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  .section { display: flex; flex-direction: column; width: 100%; gap: 10px; }
  .sec-head { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .sec-title { font-size: 13px; font-weight: 600; color: var(--sail-ink-body); }
  .sec-host { font-size: 11.5px; color: var(--sail-ink-muted); }
</style>
