<script lang="ts">
  import type { ComponentProps } from 'svelte'
  import { ServiceIcon } from '@mcp-gateway/ui/views/services'
  import { getMarketIcon, loadMarketIcon } from './marketIcons.svelte'

  let { id, iconUrl = '', ...presentation }: Omit<ComponentProps<typeof ServiceIcon>, 'src'> & {
    id: string; iconUrl?: string
  } = $props()
  $effect(() => loadMarketIcon(id, iconUrl))
</script>

<ServiceIcon {...presentation} src={getMarketIcon(id, iconUrl)} />
