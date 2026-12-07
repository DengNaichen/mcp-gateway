<script lang="ts">
  // renderOverviewSetupBanner: day-0 / unverified setup guard.
  import { t } from '../../core/i18n.js'
  import { Button, StatusDot } from '../../sail/index.js'
  import '../../styles/sail.css'

  let { toolsReady, actionLabel, onaction, ondismiss }: {
    toolsReady: boolean; actionLabel: string; onaction: () => void; ondismiss: () => void
  } = $props()
</script>

<div class="banner">
  <div class="left">
    <StatusDot color="var(--sail-warning-ink)" />
    <span class="title">{toolsReady ? t('overview.banner.await_client') : t('overview.banner.no_tools')}</span>
  </div>
  <div class="right">
    <Button size="sm" onclick={onaction}>{actionLabel}</Button>
    <button class="x" type="button" aria-label={t('overview.banner.dismiss')} title={t('overview.banner.dismiss')} onclick={ondismiss}>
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
