<script lang="ts">
  // renderMarketCard + renderMarketIcon + renderMarketChip.
  import '$lib/sail/sail.css'
  import { route } from '$lib/router.svelte'
  import { t } from '$lib/i18n'
  import { Button, QuietStatus } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
  import type { MarketServer } from '$lib/mock/market'
  import Chip from './Chip.svelte'
  import { authChipLabel, hasRequiredInputs, installFromMarket, isInstalled, mk, openInputModal, runsLabel } from './state.svelte'
  import MarketIcon from './MarketIcon.svelte'

  let { item }: { item: MarketServer } = $props()
  const installed = $derived(isInstalled(scenario(), item))
  const busy = $derived(mk.installingId === item.id)
  const chip = $derived(authChipLabel(item))
  const label = $derived(
    busy
      ? item.sign_in ? t('common.signing_in') : t('common.adding')
      : hasRequiredInputs(item) ? t('market.action.add_with_inputs') : t('common.add'),
  )
  function add() {
    if (hasRequiredInputs(item)) openInputModal(item)
    else void installFromMarket(scenario(), item)
  }
</script>

<div class="card sail-elev-card">
  <div class="top">
    <div class="head">
      <MarketIcon {item} />
      <div class="meta">
        <span class="title">{item.title}</span>
        <div class="sub">
          {#if item.publisher.trim().toLowerCase() !== item.title.trim().toLowerCase()}
            <span class="pub ellipsis">{item.publisher}</span>
          {/if}
          <Chip label={runsLabel(item.runs)} />
          {#if chip}<Chip label={chip} />{/if}
        </div>
      </div>
    </div>
    <p class="desc">{item.description}</p>
  </div>
  <div class="foot">
    <span class="sid mono">{item.server_id}</span>
    {#if installed}
      <div class="inst">
        <QuietStatus label={t('common.connected')} dotColor="var(--sail-success-ink)" textColor="var(--sail-success-ink)" />
        <Button size="sm" onclick={() => route.go(`/app/services/${item.server_id}`)}>{t('common.view')}</Button>
      </div>
    {:else}
      <Button size="sm" disabled={mk.installingId !== ''} onclick={add}>{label}</Button>
    {/if}
  </div>
</div>

<style>
  .card { display: flex; flex-direction: column; justify-content: space-between; width: 100%; height: 100%; padding: 16px; gap: 12px; border-radius: 10px; background: var(--sail-bg-surface); }
  .top { display: flex; flex-direction: column; gap: 10px; width: 100%; }
  .head { display: flex; align-items: center; gap: 10px; width: 100%; }
  .meta { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 3px; }
  .title { font-size: 13.5px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .sub { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .pub { min-width: 0; color: var(--sail-ink-muted); font-size: 11.5px; }
  .desc { margin: 0; font-size: 12.5px; line-height: 1.45; color: var(--sail-ink-body); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .foot { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .sid { flex: 1 1 0; min-width: 0; font-size: 11.5px; color: var(--sail-ink-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .inst { display: flex; align-items: center; gap: 8px; }
</style>
