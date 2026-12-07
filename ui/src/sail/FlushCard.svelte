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
    border-radius: var(--sail-radius-lg);
    background: var(--sail-bg-surface);
    overflow: hidden;
  }
</style>
