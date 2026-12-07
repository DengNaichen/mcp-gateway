<script lang="ts">
  // ovRenderArrowLinkBtn: quiet text link with a trailing arrow.
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  let { label, onclick }: { label: string; onclick: () => void } = $props()
</script>

<button class="link" type="button" {onclick}>
  <span>{label}</span>
  <Icon name="arrowRight" size={12} />
</button>

<style>
  .link {
    display: inline-flex;
    align-items: center;
    gap: var(--sail-space-1);
    padding: 2px var(--sail-space-1_5);
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    color: var(--sail-ink-muted);
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    white-space: nowrap;
    cursor: pointer;
    transition:
      background-color var(--sail-duration-hover-out) var(--sail-ease),
      color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .link:hover { background: var(--sail-accent-soft); color: var(--sail-accent); transition-duration: 0ms; }
  .link:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
</style>
