<script lang="ts">
  // Market card aligned with service-detail.html: 2-layer clean card with
  // avatar + title + concise single-line meta + top-right Connect button (or quiet Installed tag, no green dot).
  import '$lib/sail/sail.css'
  import { route } from '$lib/router.svelte'
  import { t } from '$lib/i18n'
  import { Button } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
  import type { MarketServer } from '$lib/mock/market'
  import { hasRequiredInputs, installFromMarket, isInstalled, mk, openInputModal } from './state.svelte'
  import MarketIcon from './MarketIcon.svelte'

  let { item }: { item: MarketServer } = $props()
  const installed = $derived(isInstalled(scenario(), item))
  const busy = $derived(mk.installingId === item.id)

  const metaLine = $derived.by(() => {
    if (item.transport === 'stdio') return t('market.meta.local_stdio')
    if (item.sign_in) return t('market.meta.remote_sign_in')
    const required = (item.inputs ?? []).filter((i) => i.required)
    if (required.some((i) => i.secret)) return t('market.meta.remote_creds')
    if (required.length) return t('market.meta.remote_params')
    return t('market.meta.remote')
  })

  const label = $derived(
    busy
      ? item.sign_in ? t('common.signing_in') : t('common.adding')
      : hasRequiredInputs(item) ? t('market.action.connect_with_inputs') : t('market.action.connect'),
  )

  function add() {
    if (hasRequiredInputs(item)) openInputModal(item)
    else void installFromMarket(scenario(), item)
  }
</script>

<div class="card sail-elev-card">
  <div class="top">
    <div class="brand">
      <MarketIcon {item} />
      <div class="meta">
        <span class="title ellipsis">{item.title}</span>
        <span class="auth ellipsis">{metaLine}</span>
      </div>
    </div>
    {#if installed}
      <button type="button" class="installed-tag" onclick={() => route.go(`/app/services/${item.server_id}`)}>
        {t('common.connected')}
      </button>
    {:else}
      <Button size="sm" disabled={mk.installingId !== ''} onclick={add}>{label}</Button>
    {/if}
  </div>
  <p class="desc">{item.description}</p>
</div>

<style>
  .card { display: flex; flex-direction: column; justify-content: space-between; width: 100%; height: 100%; padding: 14px 16px; gap: 12px; border-radius: 10px; background: var(--sail-bg-surface); }
  .top { display: flex; align-items: flex-start; justify-content: space-between; width: 100%; gap: 10px; }
  .brand { display: flex; align-items: center; gap: 10px; min-width: 0; flex: 1 1 0; }
  .meta { display: flex; flex-direction: column; min-width: 0; flex: 1 1 0; gap: 2px; }
  .title { font-size: 14px; font-weight: 600; line-height: 1.25; color: var(--sail-ink-strong); }
  .auth { font-size: 11.5px; color: var(--sail-ink-faint); }
  .desc { margin: 0; font-size: 12.5px; line-height: 1.45; color: var(--sail-ink-muted); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .installed-tag { flex-shrink: 0; padding: 4px 8px; border: 0; border-radius: 6px; background: transparent; font-size: 12px; color: var(--sail-ink-faint); white-space: nowrap; cursor: pointer; }
  .installed-tag:hover { background: var(--sail-bg-hover); color: var(--sail-ink-body); }
</style>
