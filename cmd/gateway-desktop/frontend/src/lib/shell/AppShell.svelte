<script lang="ts">
  // Desktop window chrome: unified baseplate + tabless titlebar (back/forward) +
  // transparent sidebar + inset rounded content card.
  import type { Snippet } from 'svelte'
  import QuickSearch from './QuickSearch.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import ToastHost from '@mcp-gateway/ui/core/ToastHost.svelte'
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
        <main class="viewport sail-scroll">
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
    height: 36px;
    flex-shrink: 0;
    padding: 0 var(--sail-space-4);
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
    width: var(--sail-control-h-xs);
    height: var(--sail-control-h-xs);
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: transparent;
    color: var(--sail-ink-muted);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    transition:
      background-color var(--sail-duration-hover-out) var(--sail-ease),
      color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .chrome-btn:hover:not(:disabled) {
    background: var(--sail-bg-muted);
    color: var(--sail-ink-strong);
    transition-duration: 0ms;
  }
  .chrome-btn:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .chrome-btn:disabled { opacity: 0.35; cursor: default; }

  .body {
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .card-stage {
    flex: 1;
    min-width: 0;
    min-height: 0;
    padding: 0 var(--sail-space-2) var(--sail-space-2) 0;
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
    border-radius: var(--sail-radius-lg);
    box-shadow: var(--sail-card-shadow);
    overflow: hidden;
  }

  .card-header {
    height: 44px;
    flex-shrink: 0;
    padding: 0 var(--sail-space-6);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--sail-space-3);
    border-bottom: 1px solid var(--sail-divider);
    background: var(--sail-bg-canvas);
  }

  .crumbs { display: flex; align-items: center; gap: var(--sail-space-1_5); min-width: 0; font-size: var(--sail-text-sm); }
  .crumb-title { font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .crumb-link {
    padding: 2px var(--sail-space-1_5);
    border-radius: var(--sail-radius-xs);
    border: 0;
    background: none;
    color: var(--sail-ink-muted);
    transition:
      background-color var(--sail-duration-hover-out) var(--sail-ease),
      color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .crumb-link:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .crumb-link:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .sep { color: var(--sail-ink-faint); }
  .crumb-current { font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .viewport { flex: 1; overflow-y: auto; padding: var(--sail-space-6) var(--sail-space-8); }
  .content { max-width: 1200px; margin: 0 auto; display: flex; flex-direction: column; gap: var(--sail-space-6); }
</style>
