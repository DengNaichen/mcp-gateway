<script lang="ts">
  // theme.ClientIcon + ui.Image(...).Size(n, n).TextColor(SailInkStrong); renders nothing for unknown ids.
  import { clientIcon } from './clientIcons'
  let { id, size = 14 }: { id: string; size?: number } = $props()
  const svg = $derived(clientIcon(id))
</script>

{#if svg}<span class="ci" style:width="{size}px" style:height="{size}px">{@html svg}</span>{/if}

<style>
  .ci { display: inline-flex; flex-shrink: 0; color: var(--sail-ink-strong); }
  .ci :global(svg) { width: 100%; height: 100%; }
</style>
