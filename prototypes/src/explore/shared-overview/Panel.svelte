<script lang="ts">
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  const src = $derived('#/app/overview?' + new URLSearchParams({ ...Object.fromEntries(route.query), panel: '1' }))
</script>

<iframe title="独立概览窗口" {src}></iframe>
<style>iframe { border: 0; width: 100%; height: 760px; }</style>
