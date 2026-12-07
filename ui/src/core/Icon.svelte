<script lang="ts">
  import { icons, type IconName } from './icons.js'

  let { name, size = 15 }: { name: IconName; size?: number } = $props()
</script>

<span class="icon" style:width="{size}px" style:height="{size}px">{@html icons[name]}</span>

<style>
  .icon { display: inline-flex; flex-shrink: 0; }
  .icon :global(svg) { width: 100%; height: 100%; }
</style>
