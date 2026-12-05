<script lang="ts">
  // Service detail (#/app/services/<id>): cmd/gateway-desktop/internal/services/services_detail.go.
  // Like the desktop, an id that is not in the registry falls back to the list
  // (RenderServices clears the active service when it cannot be found).
  import { route } from '$lib/router.svelte'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { server } from '$lib/mock/services'
  import Body from './Body.svelte'

  let { id, sub }: { id: string; sub: string[] } = $props()
  const sc = $derived(scenario())
  const found = $derived(server(sc, id) !== undefined)

  $effect(() => {
    if (!found) {
      const q = route.query.toString()
      location.replace(`#/app/services${q ? `?${q}` : ''}`)
    }
  })
</script>

{#if found}
  {#key `${sc}|${id}`}
    <Body {id} {sc} {sub} />
  {/key}
{/if}
