<script lang="ts">
  // renderRepoMatrixServiceIcon: brand icon when available, else the generic server glyph.
  import Icon from '$lib/Icon.svelte'
  let { size = 15 }: { size?: number } = $props()
</script>

<span class="ico"><Icon name="server" {size} /></span>

<style>
  .ico { display: inline-flex; flex-shrink: 0; color: var(--sail-ink-muted); }
</style>
