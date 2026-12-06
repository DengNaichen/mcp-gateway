<script lang="ts">
  // renderOverviewSetupBanner: day-0 / unverified setup guard.
  import { t } from '$lib/i18n'
  import { route } from '$lib/router.svelte'
  import { Button, StatusDot } from '$lib/sail'
  import '$lib/sail/sail.css'
  import { requestAddService } from '../services/add/state.svelte'
  import { ov } from './state.svelte'

  let { toolsReady, realServerCount }: { toolsReady: boolean; realServerCount: number } = $props()

  function addService() {
    requestAddService()
    route.go('/app/services')
  }
  function toolsAction() {
    if (realServerCount === 0) addService()
    else route.go('/app/services')
  }
</script>

<div class="banner">
  <div class="left">
    <StatusDot color="var(--sail-warning-ink)" />
    <span class="title">{toolsReady ? t('overview.banner.await_client') : t('overview.banner.no_tools')}</span>
  </div>
  <div class="right">
    {#if !toolsReady}
      <Button size="sm" onclick={toolsAction}>{realServerCount === 0 ? t('overview.banner.connect_service') : t('overview.banner.enable_tools')}</Button>
    {:else}
      <Button size="sm" onclick={() => route.go('/app/clients')}>{t('nav.clients')}</Button>
    {/if}
    <button class="x" type="button" aria-label={t('overview.banner.dismiss')} title={t('overview.banner.dismiss')} onclick={() => (ov.bannerDismissed = true)}>
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18" /><path d="m6 6 12 12" /></svg>
    </button>
  </div>
</div>

<style>
  .banner { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 12px 16px; gap: 12px; border-radius: 8px; background: var(--sail-warning-bg); border: 1px solid var(--sail-warning-border); }
  .left { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: 8px; }
  .title { font-size: 13px; font-weight: 600; color: var(--sail-warning-ink); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .right { display: flex; align-items: center; flex-shrink: 0; gap: 8px; }
  .x { display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 24px; border: 0; border-radius: 5px; background: transparent; color: var(--sail-warning-ink); cursor: pointer; }
  .x:hover { background: var(--sail-warning-hover); }
</style>
