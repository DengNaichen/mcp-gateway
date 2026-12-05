<script lang="ts">
  // Routes:
  //   #/app/<page>/<…path>   current desktop app, page by page
  //   #/explore              list of open explorations
  //   #/explore/<id>         one exploration (usually a <Compare>)
  // Query (?theme=dark&scenario=attention&layout=…) carries prototype controls.
  import { route } from '$lib/router.svelte'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { server } from '$lib/mock/services'
  import AppShell from '$lib/shell/AppShell.svelte'
  import ProtoBar from '$lib/shell/ProtoBar.svelte'
  import { pages } from '$pages/index'
  import { explorations } from '$explore/index'

  $effect(() => {
    document.documentElement.dataset.theme = route.param('theme', 'light')
  })

  const area = $derived(route.segments[0] ?? 'app')
  const page = $derived(pages.find((p) => p.id === route.segments[1]) ?? pages[0])
  const sub = $derived(route.segments.slice(2))
  const crumb = $derived(page.id === 'services' && sub[0] ? (server(scenario(), sub[0])?.name ?? sub[0]) : null)
  const exploration = $derived(explorations.find((e) => e.id === route.segments[1]))
</script>

{#if area === 'explore'}
  <div class="explore">
    {#if exploration}
      <h1>{exploration.title}</h1>
      <p class="summary">{exploration.summary}</p>
      {#await exploration.load() then m}<m.default />{/await}
    {:else}
      <h1>探索</h1>
      {#if explorations.length === 0}
        <p class="summary">暂无进行中的探索。</p>
      {/if}
      <ul>
        {#each explorations as e (e.id)}
          <li><a href="#/explore/{e.id}">{e.title}</a> — {e.summary}</li>
        {/each}
      </ul>
    {/if}
  </div>
{:else}
  <AppShell active={page.id} {crumb} onnavigate={(id) => route.go(`/app/${id}`)}>
    {#key page.id}
      {#await page.load() then m}<m.default path={sub} />{/await}
    {/key}
  </AppShell>
{/if}

<ProtoBar />

<style>
  .explore { padding: 32px 40px 80px; overflow-y: auto; height: 100%; }
  h1 { font-size: 20px; color: var(--sail-ink-strong); margin: 0 0 4px; }
  .summary { color: var(--sail-ink-muted); margin: 0 0 20px; }
  a { color: var(--sail-accent); }
</style>
