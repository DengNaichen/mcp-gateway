<script lang="ts">
  // /app/services → list; /app/services/<id> → detail (cmd/gateway-desktop/internal/services).
  import type { PageProps } from '../index'
  import List from './List.svelte'
  import Detail from './detail/Detail.svelte'

  let { path }: PageProps = $props()
</script>

{#if path[0]}
  <Detail id={path[0]} sub={path.slice(1)} />
{:else}
  <List />
{/if}
