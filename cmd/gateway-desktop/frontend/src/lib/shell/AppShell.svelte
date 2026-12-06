<script lang="ts">
  // Mirrors the desktop window chrome: sidebar + top bar (breadcrumb, quick search) +
  // scrollable page viewport (padding 28/32, max width 1200, gap 24).
  // cmd/gateway-desktop/frontend/src/Application.svelte renderMainWorkspace / renderTopBar.
  import type { Snippet } from 'svelte'
  import QuickSearch from './QuickSearch.svelte'
  import { t } from '$lib/i18n'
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

</script>

<div class="window">
  <Sidebar {active} {onnavigate} />
  <div class="main">
    <header class="topbar">
      <div class="crumbs">
        {#if crumb}
          <button class="crumb-link" onclick={() => onnavigate(active)}>{t('app.topbar.services')}</button>
          <span class="sep">/</span>
          <span class="crumb-current ellipsis">{crumb}</span>
        {:else}
          <span class="crumb-title">{t(`nav.${active}`)}</span>
        {/if}
      </div>
      <QuickSearch />
    </header>
    <main class="viewport">
      <div class="content">{@render children()}</div>
    </main>
  </div>
  <ToastHost />
</div>

<style>
  .window { display: flex; height: 100%; min-height: 0; background: var(--sail-bg-canvas); }
  .main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .topbar {
    --app-region: drag;
    height: 50px; flex-shrink: 0; padding: 0 32px; display: flex; align-items: center; justify-content: space-between; gap: 12px;
    border-bottom: 1px solid var(--sail-divider); background: var(--sail-bg-canvas);
  }
  .crumbs { display: flex; align-items: center; gap: 6px; min-width: 0; font-size: 13px; }
  .crumb-title { font-weight: 500; color: var(--sail-ink-muted); }
  .topbar :global(button), .topbar :global(input) { --app-region: no-drag; }
  .crumb-link { padding: 2px 4px; border-radius: 4px; border: 0; background: none; color: var(--sail-ink-muted); }
  .crumb-link:hover { background: var(--sail-bg-hover); }
  .sep { color: var(--sail-ink-faint); }
  .crumb-current { font-weight: 600; color: var(--sail-ink-strong); }
  .viewport { flex: 1; overflow-y: auto; padding: 28px 32px; }
  .content { max-width: 1200px; margin: 0 auto; display: flex; flex-direction: column; gap: 24px; }
</style>
