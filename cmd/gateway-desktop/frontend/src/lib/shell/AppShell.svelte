<script lang="ts">
  // Desktop window chrome: unified baseplate + tabless titlebar (back/forward) +
  // transparent sidebar + inset rounded content card.
  import type { Snippet } from 'svelte'
  import QuickSearch from './QuickSearch.svelte'
  import { t } from '$lib/i18n'
  import { route } from '$lib/router.svelte'
  import ToastHost from '$lib/ToastHost.svelte'
  import Sidebar from './Sidebar.svelte'

  let {
    active,
    crumb = null,
    onnavigate,
    children,
  }: {
    active: string
    /** Second breadcrumb level, e.g. the service name on a service detail page. */
    crumb?: string | null
    onnavigate: (id: string) => void
    children: Snippet
  } = $props()

  const isMac = typeof navigator !== 'undefined' && /mac/i.test(navigator.platform)
</script>

<div class="window">
  <header class="chrome-bar" class:mac={isMac}>
    <div class="nav-history" role="group" aria-label={t('app.topbar.history')}>
      <button
        type="button"
        class="chrome-btn"
        disabled={!route.canBack}
        onclick={() => route.back()}
        title="{t('app.topbar.back')} (⌘[)"
        aria-label={t('app.topbar.back')}
      >
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="m15 18-6-6 6-6" />
        </svg>
      </button>
      <button
        type="button"
        class="chrome-btn"
        disabled={!route.canForward}
        onclick={() => route.forward()}
        title="{t('app.topbar.forward')} (⌘])"
        aria-label={t('app.topbar.forward')}
      >
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="m9 18 6-6-6-6" />
        </svg>
      </button>
    </div>
  </header>

  <div class="body">
    <Sidebar {active} {onnavigate} />
    <div class="card-stage">
      <div class="card">
        <header class="card-header">
          <div class="crumbs">
            {#if crumb}
              <button class="crumb-link" onclick={() => onnavigate(active)}>{t('app.topbar.services')}</button>
              <span class="sep">/</span>
              <span class="crumb-current ellipsis">{crumb}</span>
            {:else}
              <span class="crumb-title">{t(`nav.${active}`)}</span>
            {/if}
          </div>
        </header>
        <main class="viewport">
          <div class="content">{@render children()}</div>
        </main>
      </div>
    </div>
  </div>

  <QuickSearch hideTrigger />
  <ToastHost />
</div>

<style>
  .window {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
    background: var(--sail-bg-sidebar);
  }

  .chrome-bar {
    --app-region: drag;
    height: 38px;
    flex-shrink: 0;
    padding: 0 14px 0 16px;
    display: flex;
    align-items: center;
  }
  .chrome-bar.mac { padding-left: 84px; }

  .nav-history {
    --app-region: no-drag;
    display: inline-flex;
    align-items: center;
    gap: 2px;
  }

  .chrome-btn {
    width: 26px;
    height: 26px;
    border: 0;
    border-radius: 6px;
    background: transparent;
    color: var(--sail-ink-muted);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    transition: background-color 120ms ease, color 120ms ease;
  }
  .chrome-btn:hover:not(:disabled) {
    background: var(--sail-bg-muted);
    color: var(--sail-ink-strong);
  }
  .chrome-btn:disabled {
    opacity: 0.34;
    cursor: default;
  }

  .body {
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .card-stage {
    flex: 1;
    min-width: 0;
    min-height: 0;
    padding: 0 8px 8px 0;
    display: flex;
  }

  .card {
    flex: 1;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--sail-bg-canvas);
    border: 1px solid var(--sail-border);
    border-radius: 10px;
    box-shadow: var(--sail-card-shadow);
    overflow: hidden;
  }

  .card-header {
    height: 44px;
    flex-shrink: 0;
    padding: 0 24px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    border-bottom: 1px solid var(--sail-divider);
    background: var(--sail-bg-canvas);
  }

  .crumbs { display: flex; align-items: center; gap: 6px; min-width: 0; font-size: 13px; }
  .crumb-title { font-weight: 600; color: var(--sail-ink-strong); }
  .crumb-link { padding: 2px 4px; border-radius: 4px; border: 0; background: none; color: var(--sail-ink-muted); }
  .crumb-link:hover { background: var(--sail-bg-hover); }
  .sep { color: var(--sail-ink-faint); }
  .crumb-current { font-weight: 600; color: var(--sail-ink-strong); }
  .viewport { flex: 1; overflow-y: auto; padding: 24px 28px; }
  .content { max-width: 1200px; margin: 0 auto; display: flex; flex-direction: column; gap: 24px; }
</style>
