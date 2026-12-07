<script lang="ts">
  // Market card: 2-layer clean card with
  // avatar + title + concise single-line meta + top-right Connect button (or quiet Installed tag, no green dot).
  import '@mcp-gateway/ui/styles/sail.css'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button } from '@mcp-gateway/ui/sail'
  import { scenario } from '$data/scenario.svelte'
  import type { MarketServer } from '$data/market'
  import { hasRequiredInputs, installFromMarket, isInstalled, mk, openInputModal } from './state.svelte'
  import RegistryIcon from '$lib/RegistryIcon.svelte'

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
      <RegistryIcon id={item.id} name={item.title} iconUrl={item.icon} --service-initial-size="var(--sail-text-sm)" />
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
  .card {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    width: 100%;
    height: 100%;
    padding: var(--sail-space-4);
    gap: var(--sail-space-3);
    border-radius: var(--sail-radius-lg);
    background: var(--sail-bg-surface);
  }
  .top { display: flex; align-items: flex-start; justify-content: space-between; width: 100%; gap: var(--sail-space-3); }
  .brand { display: flex; align-items: center; gap: var(--sail-space-3); min-width: 0; flex: 1 1 0; }
  .meta { display: flex; flex-direction: column; min-width: 0; flex: 1 1 0; gap: 2px; }
  .title { font-size: var(--sail-text-md); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); line-height: var(--sail-leading-tight); color: var(--sail-ink-strong); }
  .auth { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
  .desc { margin: 0; font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--sail-ink-muted); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .installed-tag {
    flex-shrink: 0;
    padding: var(--sail-space-1) var(--sail-space-2);
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: transparent;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-faint);
    white-space: nowrap;
    cursor: pointer;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .installed-tag:hover { background: var(--sail-bg-hover); color: var(--sail-ink-body); }
  .installed-tag:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
</style>
