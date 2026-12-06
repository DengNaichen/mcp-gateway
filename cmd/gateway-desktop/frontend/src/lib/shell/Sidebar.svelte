<script lang="ts">
  // Mirrors renderSidebar / renderNavGroup / renderNavItem in cmd/gateway-desktop/frontend/src/Application.svelte.
  import Icon from '$lib/Icon.svelte'
  import { icons } from '$lib/icons'
  import { t } from '$lib/i18n'
  import { openExternal } from '$data/settings'
  import { scenario } from '$data/scenario.svelte'
  import { pages } from '$pages/index'

  let { active, onnavigate }: { active: string; onnavigate: (id: string) => void } = $props()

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
    {#if badge}
      <span class="badge tnum {badge.tone ?? ''}">{badge.text}</span>
    {/if}
  </button>
{/snippet}

<aside class="sidebar">
  <div class="brand">
    <span class="logo">{@html icons.logo}</span>
    <span class="name ellipsis">MCP Gateway</span>
  </div>
  <nav class="groups">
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
      title="GitHub · DengNaichen/mcp-gateway"
      aria-label="GitHub"
      onclick={() => openExternal('github')}
    >
      <Icon name="github" size={16} />
    </button>
  </div>
</aside>

<style>
  .sidebar {
    width: 228px; flex-shrink: 0; height: 100%; display: flex; flex-direction: column;
    background: var(--sail-bg-sidebar); border-right: 1px solid var(--sail-border);
  }
  /* topPad = TitleBar.Bottom + 10, clearing the macOS traffic lights. */
  .brand { display: flex; align-items: center; gap: 9px; padding: 42px 16px 14px; }
  .logo {
    width: 24px; height: 24px; border-radius: 6px; overflow: hidden; flex-shrink: 0;
    border: 1px solid var(--sail-surface-border); display: inline-flex;
  }
  .logo :global(svg) { width: 100%; height: 100%; }
  .name { font-size: 13.5px; font-weight: 700; color: var(--sail-ink-strong); }
  .groups { flex: 1; overflow-y: auto; padding: 4px 10px 10px; display: flex; flex-direction: column; gap: 18px; }
  .group { display: flex; flex-direction: column; gap: 2px; }
  .heading { padding: 2px 10px; font-size: 11px; font-weight: 600; color: var(--sail-ink-faint); }
  .footer { padding: 8px 10px 12px; border-top: 1px solid var(--sail-divider); display: flex; align-items: center; gap: 6px; }
  .footer .nav-item { flex: 1; min-width: 0; width: auto; }
  .gh-btn {
    width: 32px; height: 32px; flex-shrink: 0; display: inline-flex; align-items: center; justify-content: center;
    border-radius: 6px; border: 0; background: none; color: var(--sail-ink-muted);
  }
  .gh-btn:hover { background: var(--sail-bg-muted); color: var(--sail-ink-strong); }
  .nav-item {
    width: 100%; display: flex; align-items: center; gap: 9px; padding: 7px 10px; border-radius: 6px;
    border: 0; background: none; text-align: left;
  }
  .nav-item:hover:not(.active) { background: var(--sail-bg-muted); }
  .nav-item.active {
    /* mygo borders do not take layout space: draw it as an inset ring. */
    background: var(--sail-bg-surface);
    box-shadow: inset 0 0 0 var(--sail-elevation-border-width) var(--sail-surface-border), var(--sail-control-shadow);
  }
  .nav-icon { display: inline-flex; color: var(--sail-ink-muted); }
  .active .nav-icon { color: var(--sail-accent); }
  .label { flex: 1; font-size: 13px; font-weight: 500; color: var(--sail-ink-body); }
  .active .label { font-weight: 600; color: var(--sail-ink-strong); }
  .badge { font-size: 11.5px; font-weight: 500; color: var(--sail-ink-faint); white-space: nowrap; }
  .active .badge { color: var(--sail-accent); }
  .badge.danger { color: var(--sail-danger-ink); font-weight: 600; }
  .badge.warning { color: var(--sail-warning-ink); font-weight: 600; }
</style>
