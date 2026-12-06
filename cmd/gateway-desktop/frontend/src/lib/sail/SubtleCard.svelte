<script lang="ts">
  import type { Snippet } from 'svelte'
  let { children }: { children?: Snippet } = $props()
</script>

<div class="subtle">{@render children?.()}</div>

<style>
  .subtle { display: flex; flex-direction: column; width: 100%; padding: 14px 16px; gap: 10px; border-radius: 8px; background: var(--sail-bg-subtle); }
</style>
