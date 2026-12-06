<script lang="ts">
  // ovRenderArrowLinkBtn: quiet text link with a trailing arrow.
  import Icon from '$lib/Icon.svelte'
  let { label, onclick }: { label: string; onclick: () => void } = $props()
</script>

<button class="link" type="button" {onclick}>
  <span>{label}</span>
  <Icon name="arrowUpRight" size={12} />
</button>

<style>
  .link { display: inline-flex; align-items: center; gap: 4px; padding: 2px 6px; border: 0; border-radius: 4px; background: transparent; color: var(--sail-ink-muted); font-size: 12px; font-weight: 500; white-space: nowrap; cursor: pointer; }
  .link:hover { background: var(--sail-accent-soft); color: var(--sail-accent); }
</style>
