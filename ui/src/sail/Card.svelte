<script lang="ts">
  import type { Snippet } from 'svelte'
  import '../styles/sail.css'
  let { children }: { children?: Snippet } = $props()
</script>

<div class="card sail-elev-card">{@render children?.()}</div>

<style>
  .card {
    display: flex;
    flex-direction: column;
    width: 100%;
    padding: var(--sail-space-5);
    gap: var(--sail-space-4);
    border-radius: var(--sail-radius-lg);
    background: var(--sail-bg-surface);
  }
</style>
