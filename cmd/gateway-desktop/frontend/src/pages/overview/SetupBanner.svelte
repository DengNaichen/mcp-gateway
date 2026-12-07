<script lang="ts">
  // renderOverviewSetupBanner: day-0 / unverified setup guard.
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { Button, StatusDot } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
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
  .banner {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-3);
    border-radius: var(--sail-radius-md);
    background: var(--sail-warning-bg);
    border: 1px solid var(--sail-warning-border);
  }
  .left { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: var(--sail-space-2); }
  .title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-warning-ink); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .right { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-2); }
  .x {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: var(--sail-control-h-xs);
    height: var(--sail-control-h-xs);
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    color: var(--sail-warning-ink);
    cursor: pointer;
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .x:hover { background: var(--sail-warning-hover); }
  .x:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
</style>
