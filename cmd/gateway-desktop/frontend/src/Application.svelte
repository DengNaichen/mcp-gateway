<script lang="ts">
  // Routes:
  //   #/app/<page>/<…path>   current desktop app, page by page
  //   #/explore              list of open explorations
  //   #/explore/<id>         one exploration (usually a <Compare>)
  // Query (?theme=dark&scenario=attention&layout=…) carries prototype controls.
  import { route } from '$lib/router.svelte'
  import { scenario } from '$data/scenario.svelte'
  import { buildView } from '$pages/services/detail/store.svelte'
  import { ls } from '$pages/services/list/model.svelte'
  import AppShell from '$lib/shell/AppShell.svelte'
  import { pages } from '$pages/index'

  const systemTheme = window.matchMedia('(prefers-color-scheme: dark)')
  let systemDark = $state(systemTheme.matches)
  const resolvedTheme = $derived(route.param('theme') || (systemDark ? 'dark' : 'light'))

  $effect(() => {
    const sync = (event: MediaQueryListEvent) => (systemDark = event.matches)
    systemTheme.addEventListener('change', sync)
    return () => systemTheme.removeEventListener('change', sync)
  })

  function shortcuts(event: KeyboardEvent) {
    if ((event.metaKey || event.ctrlKey) && event.key === ',') {
      event.preventDefault()
      route.go('/app/settings')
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
    {#key page.id + ':' + route.param('lang')}
      {#await page.load() then m}<m.default path={sub} />{/await}
    {/key}
  </AppShell>