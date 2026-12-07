<script lang="ts">
  // Prototype controls (not product UI): where am I, theme, scenario.
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { scenario, scenarios } from '$data/scenario.svelte'

  let { theme }: { theme: string } = $props()
  const query = $derived(route.query.toString())
  const href = (path: string) => `#${path}${query ? '?' + query : ''}`
  const inApp = $derived(route.segments[0] !== 'explore')
</script>

<div class="protobar">
  <a href={href('/app/overview')} class:on={inApp}>当前应用</a>
  <a href={href('/explore')} class:on={!inApp}>探索</a>
  <span class="sep"></span>
  <select value={scenario()} onchange={(e) => route.setParam('scenario', e.currentTarget.value)} title="场景">
    {#each Object.entries(scenarios) as [id, label] (id)}
      <option value={id}>{id} · {label}</option>
    {/each}
  </select>
  <button onclick={() => route.setParam('theme', theme === 'dark' ? 'light' : 'dark')}>
    {theme === 'dark' ? '☾ 深色' : '☀ 浅色'}
  </button>
</div>

<style>
  .protobar {
    position: fixed; left: 50%; bottom: 14px; transform: translateX(-50%); z-index: 1000;
    display: flex; align-items: center; gap: 4px; padding: 4px; border-radius: 999px;
    background: #111827e6; color: #e5e7eb; font-size: 12px; box-shadow: 0 8px 24px #0004;
    backdrop-filter: blur(8px);
  }
  a, button, select {
    color: inherit; text-decoration: none; background: none; border: 0; padding: 4px 10px; border-radius: 999px; font-size: 12px;
  }
  select { max-width: 260px; }
  select option { color: #111; }
  a.on { background: #ffffff26; font-weight: 600; }
  a:hover, button:hover { background: #ffffff1a; }
  .sep { width: 1px; height: 16px; background: #ffffff33; margin: 0 2px; }
</style>
