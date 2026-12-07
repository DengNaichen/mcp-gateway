<script lang="ts">
  import Application from '../../cmd/gateway-desktop/frontend/src/Application.svelte'
  import ProtoBar from './lib/ProtoBar.svelte'
  import { explorations } from '$explore/index'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  const systemTheme = window.matchMedia('(prefers-color-scheme: dark)')
  let systemDark = $state(systemTheme.matches)
  const resolvedTheme = $derived(route.param('theme') || (systemDark ? 'dark' : 'light'))

  $effect(() => {
    const sync = (event: MediaQueryListEvent) => (systemDark = event.matches)
    systemTheme.addEventListener('change', sync)
    return () => systemTheme.removeEventListener('change', sync)
  })

  $effect(() => {
    document.documentElement.dataset.theme = resolvedTheme
    document.documentElement.lang = route.param('lang') === 'en' ? 'en' : 'zh-CN'
  })

  const area = $derived(route.segments[0] ?? 'app')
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
  <Application />
{/if}

{#if route.param('panel') !== '1'}<ProtoBar theme={resolvedTheme} />{/if}

<style>
  .explore { padding: 32px 40px 80px; overflow-y: auto; height: 100%; }
  h1 { font-size: 20px; color: var(--sail-ink-strong); margin: 0 0 4px; }
  .summary { color: var(--sail-ink-muted); margin: 0 0 20px; }
  a { color: var(--sail-accent); }
</style>
