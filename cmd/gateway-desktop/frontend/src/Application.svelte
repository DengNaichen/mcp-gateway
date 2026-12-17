<script lang="ts">
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { scenario } from '$data/scenario.svelte'
  import { buildView } from '$pages/services/detail/store.svelte'
  import { ls } from '$pages/services/list/model.svelte'
  import { AlertBox } from '@mcp-gateway/ui/sail'
  import { AppShell, Sidebar, QuickSearch, hasShortcutModifier } from '@mcp-gateway/ui/shell'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import ToastHost from '@mcp-gateway/ui/core/ToastHost.svelte'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { openExternal, platformPreferences } from '$data/settings'
  import { searchRegistry, openServiceTool } from '$pages/services/search'
  import { ToolSearchRows } from '@mcp-gateway/ui/views/services'
  import { onMount } from 'svelte'
  import { pages } from '$pages/index'

  const platform = $derived(platformPreferences().platform)
  const systemTheme = window.matchMedia('(prefers-color-scheme: dark)')
  let systemDark = $state(systemTheme.matches)
  let loadRetry = $state(0)
  const resolvedTheme = $derived(route.param('theme') || (systemDark ? 'dark' : 'light'))

  $effect(() => {
    const sync = (event: MediaQueryListEvent) => (systemDark = event.matches)
    systemTheme.addEventListener('change', sync)
    return () => systemTheme.removeEventListener('change', sync)
  })

  function shortcuts(event: KeyboardEvent) {
    const target = event.target as HTMLElement | null
    const editable = target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)
    if (hasShortcutModifier(platform, event) && event.key === ',') {
      event.preventDefault()
      route.go('/app/settings')
    } else if (!editable && hasShortcutModifier(platform, event) && event.key === '[') {
      event.preventDefault()
      route.back()
    } else if (!editable && hasShortcutModifier(platform, event) && event.key === ']') {
      event.preventDefault()
      route.forward()
    }
  }

  $effect(() => {
    document.documentElement.dataset.theme = resolvedTheme
    document.documentElement.dataset.platform = platform.split('/')[0] ?? ''
    document.documentElement.lang = route.param('lang') === 'en' ? 'en' : 'zh-CN'
  })

  const page = $derived(pages.find((p) => p.id === route.segments[1]) ?? pages[0])
  const sub = $derived(route.segments.slice(2))
  const crumb = $derived(page.id === 'services' && sub[0] ? (buildView(scenario(), sub[0])?.server.name ?? sub[0]) : null)
  let search: QuickSearch
  const openSearch = () => { void search.open() }
  onMount(() => {
    window.addEventListener('openquicksearch', openSearch)
    return () => window.removeEventListener('openquicksearch', openSearch)
  })
  function items(group: string) {
    return pages.filter(p => p.group === group).map(p => ({
      id: p.id, icon: p.icon, label: t(p.labelKey), badge: p.badge(scenario()),
    }))
  }
  function navigate(id: string) {
    if (id === 'services' && crumb) ls.subtab = 0
    route.go(`/app/${id}`)
  }
</script>

<svelte:window onkeydown={shortcuts} />

  <AppShell title={crumb ? t('app.topbar.services') : t(page.labelKey)} {crumb} onparent={() => navigate(page.id)}
    {platform}
    onback={route.canBack ? () => route.back() : undefined} onforward={route.canForward ? () => route.forward() : undefined}>
    {#snippet sidebar()}
      <Sidebar {platform} active={page.id} brand="MCP Gateway" onnavigate={navigate} onsearch={openSearch} searchLabel={t('services.search.trigger')}
        groups={['workspace', 'observability'].map(group => ({ label: t('nav.group.' + group), items: items(group) }))}
        footerItems={items('footer')} footerAction={{ icon: 'github', label: 'GitHub · DengNaichen/mcp-gateway ↗',
          onclick: () => void openExternal('github').catch(e => toast(String(e), 'danger')) }}>
        {#snippet logo()}<Icon name="logo" size={22} />{/snippet}
      </Sidebar>
    {/snippet}
    {#snippet overlays()}
      <QuickSearch {platform} bind:this={search} hideTrigger label={t('services.search.trigger')} placeholder={t('services.search.placeholder')}>
        {#snippet results(query, close)}
          {@const results = searchRegistry(scenario(), query)}
          <ToolSearchRows results={results.tools.slice(0, 10)} compact onselect={(tool) => { openServiceTool(tool); close() }} />
          {#each results.services.slice(0, 10) as service (service.id)}
            <button type="button" class="service" onclick={() => { route.go(`/app/services/${service.id}`); close() }}>
              <Icon name="server" size={14} /><span>{service.name}</span><small>{t('nav.services')}</small>
            </button>
          {/each}
          {#if !results.tools.length && !results.services.length}<div class="empty">{t('services.search.no_match')}</div>{/if}
        {/snippet}
      </QuickSearch>
      <ToastHost />
    {/snippet}
    {#key page.id + ':' + route.param('lang') + ':' + loadRetry}
      {#if page.component}
        {@const CurrentPage = page.component}
        <div data-view={page.id === 'services' && !sub[0] && ls.subtab === 1 ? 'market' : page.id} style="display: contents">
          <CurrentPage path={sub} />
        </div>
      {:else}
        {#await page.load() then m}
          <div data-view={page.id === 'services' && !sub[0] && ls.subtab === 1 ? 'market' : page.id} style="display: contents">
            <m.default path={sub} />
          </div>
        {:catch error}
          <AlertBox
            tone="danger"
            title={t('app.page.load_failed')}
            detail={error instanceof Error ? error.message : String(error)}
            actionLabel={t('common.retry')}
            onaction={() => (loadRetry += 1)}
          />
        {/await}
      {/if}
    {/key}
  </AppShell>

<style>
  :global(:root[data-platform='windows']) {
    --sail-native-titlebar-height: var(--mygo-titlebar-height, 38px);
    --sail-native-titlebar-inset-right: var(--mygo-titlebar-inset-right, var(--mygo-titlebar-right, 0px));
  }

  small { color: var(--sail-ink-faint); font-size: var(--sail-text-2xs); }
  .service {
    display: flex;
    width: 100%;
    align-items: center;
    gap: var(--sail-space-2);
    padding: var(--sail-space-2) var(--sail-space-3);
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: transparent;
    color: var(--sail-ink-strong);
    font-size: var(--sail-text-sm);
    text-align: left;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .service:hover { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .service:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .service span { flex: 1; }
  .empty { padding: var(--sail-space-8); text-align: center; color: var(--sail-ink-muted); font-size: var(--sail-text-sm); }
</style>
