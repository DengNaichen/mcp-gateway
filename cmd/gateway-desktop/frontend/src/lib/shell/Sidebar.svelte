<script lang="ts">
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { icons } from '@mcp-gateway/ui/core/icons'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { openExternal } from '$data/settings'
  import { scenario } from '$data/scenario.svelte'
  import { pages } from '$pages/index'

  let { active, onnavigate }: { active: string; onnavigate: (id: string) => void } = $props()

  function openQuickSearch() {
    window.dispatchEvent(new CustomEvent('openquicksearch'))
  }

  const groups = [
    { key: 'workspace', heading: 'nav.group.workspace' },
    { key: 'observability', heading: 'nav.group.observability' },
  ] as const
</script>

{#snippet item(p: (typeof pages)[number])}
  {@const badge = p.badge(scenario())}
  <button class="nav-item" class:active={active === p.id} onclick={() => onnavigate(p.id)}>
    <span class="nav-icon"><Icon name={p.icon} /></span>
    <span class="label ellipsis">{t(p.labelKey)}</span>
    {#if badge?.kind === 'count'}
      <span class="badge-count tnum {badge.tone}" title={badge.title} aria-label={badge.title}>{badge.count > 99 ? '99+' : badge.count}</span>
    {:else if badge?.kind === 'dot'}
      <span class="badge-dot {badge.tone}" title={badge.title} aria-hidden={!badge.title || undefined}></span>
    {:else if badge?.kind === 'shortcut'}
      <span class="badge mono">{badge.text}</span>
    {/if}
  </button>
{/snippet}

<aside class="sidebar">
  <div class="brand">
    <span class="logo">{@html icons.logo}</span>
    <span class="name ellipsis">MCP Gateway</span>
    <button
      type="button"
      class="search-btn"
      onclick={openQuickSearch}
      title="{t('services.search.trigger')} (⌘K)"
      aria-label={t('services.search.trigger')}
    >
      <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <circle cx="11" cy="11" r="8" />
        <path d="m21 21-4.3-4.3" />
      </svg>
    </button>
  </div>
  <nav class="groups sail-scroll">
    {#each groups as g (g.key)}
      <div class="group">
        <div class="heading">{t(g.heading)}</div>
        {#each pages.filter((p) => p.group === g.key) as p (p.id)}{@render item(p)}{/each}
      </div>
    {/each}
  </nav>
  <div class="footer">
    {#each pages.filter((p) => p.group === 'footer') as p (p.id)}{@render item(p)}{/each}
    <button
      class="gh-btn"
      type="button"
      title="GitHub · DengNaichen/mcp-gateway ↗"
      aria-label="GitHub ↗"
      onclick={() => void openExternal('github').catch((e) => toast(String(e), 'danger'))}
    >
      <Icon name="github" size={15} />
      <Icon name="arrowUpRight" size={10} />
    </button>
  </div>
</aside>

<style>
  .sidebar {
    width: 224px;
    flex-shrink: 0;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: transparent;
  }
  .brand { display: flex; align-items: center; gap: var(--sail-space-2); padding: var(--sail-space-1) var(--sail-space-3) var(--sail-space-3) var(--sail-space-4); }
  .logo {
    width: 22px;
    height: 22px;
    border-radius: var(--sail-radius-sm);
    overflow: hidden;
    flex-shrink: 0;
    border: 1px solid var(--sail-surface-border);
    display: inline-flex;
  }
  .logo :global(svg) { width: 100%; height: 100%; }
  .name {
    flex: 1;
    min-width: 0;
    font-size: var(--sail-text-sm);
    font-weight: var(--sail-weight-semibold);
    letter-spacing: var(--sail-tracking-title);
    color: var(--sail-ink-strong);
  }
  .search-btn {
    width: var(--sail-control-h-xs);
    height: var(--sail-control-h-xs);
    flex-shrink: 0;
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
  .search-btn:hover { background: var(--sail-bg-muted); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .search-btn:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .groups { flex: 1; overflow-y: auto; padding: var(--sail-space-1) var(--sail-space-3) var(--sail-space-3); display: flex; flex-direction: column; gap: var(--sail-space-4); }
  .group { display: flex; flex-direction: column; gap: 0; }
  .heading {
    padding: var(--sail-space-1) var(--sail-space-2);
    font-size: var(--sail-text-2xs);
    font-weight: var(--sail-weight-medium);
    letter-spacing: var(--sail-tracking-eyebrow);
    color: var(--sail-ink-faint);
  }
  .footer { padding: var(--sail-space-2) var(--sail-space-3) var(--sail-space-3); display: flex; align-items: center; gap: var(--sail-space-1_5); }
  .footer .nav-item { flex: 1; min-width: 0; width: auto; }
  .gh-btn {
    height: var(--sail-control-h-sm);
    padding: 0 var(--sail-space-1_5);
    gap: 2px;
    flex-shrink: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--sail-radius-sm);
    border: 0;
    background: none;
    color: var(--sail-ink-muted);
    transition:
      background-color var(--sail-duration-hover-out) var(--sail-ease),
      color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .gh-btn:hover { background: var(--sail-bg-muted); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .gh-btn:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .nav-item {
    width: 100%;
    height: 32px;
    display: flex;
    align-items: center;
    gap: var(--sail-space-2);
    padding: 0 var(--sail-space-2);
    border-radius: var(--sail-radius-sm);
    border: 0;
    border-block: 1px solid transparent;
    background: none;
    background-clip: padding-box;
    text-align: left;
    transition:
      background-color var(--sail-duration-hover-out) var(--sail-ease),
      color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .nav-item:hover:not(.active) { background: var(--sail-bg-muted); background-clip: padding-box; transition-duration: 0ms; }
  .nav-item:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .nav-item.active {
    background: var(--sail-bg-surface);
    background-clip: padding-box;
    box-shadow: inset 0 0 0 1px var(--sail-surface-border), var(--sail-card-shadow);
  }
  :global(:root[data-theme="dark"]) .nav-item.active {
    box-shadow: inset 0 0 0 1px var(--sail-surface-border);
  }
  .nav-icon { display: inline-flex; color: var(--sail-ink-muted); }
  .active .nav-icon { color: var(--sail-accent); }
  .label { flex: 1; font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-body); }
  .active .label { color: var(--sail-ink-strong); }
  .badge { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-faint); white-space: nowrap; }
  .active .badge { color: var(--sail-ink-muted); }
  .badge-dot { width: 6px; height: 6px; border-radius: var(--sail-radius-pill); flex-shrink: 0; }
  .badge-dot.danger { background: var(--sail-danger-ink); }
  .badge-dot.warning { background: var(--sail-warning-ink); }
  .badge-count {
    min-width: 18px;
    height: 18px;
    padding: 0 5px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--sail-radius-pill);
    font-size: var(--sail-text-2xs);
    font-weight: var(--sail-weight-semibold);
    line-height: 1;
    flex-shrink: 0;
  }
  .badge-count.danger { background: var(--sail-danger-bg); color: var(--sail-danger-ink); border: 1px solid var(--sail-danger-border); }
  .badge-count.warning { background: var(--sail-warning-bg); color: var(--sail-warning-ink); border: 1px solid var(--sail-warning-border); }
</style>
