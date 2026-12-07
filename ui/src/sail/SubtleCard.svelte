<script lang="ts">
  import type { Snippet } from 'svelte'
  let { children }: { children?: Snippet } = $props()
</script>

<div class="subtle">{@render children?.()}</div>

<style>
  .subtle {
    display: flex;
    flex-direction: column;
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-2);
    border-radius: var(--sail-radius-md);
    background: var(--sail-bg-subtle);
    border: 1px solid var(--sail-divider);
  }
</style>
