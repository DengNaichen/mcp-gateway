<script lang="ts">
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { scenario } from '$data/scenario.svelte'
  import { buildView } from '$pages/services/detail/store.svelte'
  import { ls } from '$pages/services/list/model.svelte'
  import { AlertBox } from '@mcp-gateway/ui/sail'
  import AppShell from '$lib/shell/AppShell.svelte'
  import { pages } from '$pages/index'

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
    if ((event.metaKey || event.ctrlKey) && event.key === ',') {
      event.preventDefault()
      route.go('/app/settings')
    } else if (!editable && (event.metaKey || event.ctrlKey) && event.key === '[') {
      event.preventDefault()
      route.back()
    } else if (!editable && (event.metaKey || event.ctrlKey) && event.key === ']') {
      event.preventDefault()
      route.forward()
    }
  }

  $effect(() => {
    document.documentElement.dataset.theme = resolvedTheme
    document.documentElement.lang = route.param('lang') === 'en' ? 'en' : 'zh-CN'
  })

  const page = $derived(pages.find((p) => p.id === route.segments[1]) ?? pages[0])
  const sub = $derived(route.segments.slice(2))
  const crumb = $derived(page.id === 'services' && sub[0] ? (buildView(scenario(), sub[0])?.server.name ?? sub[0]) : null)
</script>

<svelte:window onkeydown={shortcuts} />

  <AppShell active={page.id} {crumb} onnavigate={(id) => { if (id === 'services' && crumb) ls.subtab = 0; route.go(`/app/${id}`) }}>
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
