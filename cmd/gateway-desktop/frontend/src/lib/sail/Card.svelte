<script lang="ts">
  import type { Snippet } from 'svelte'
  import './sail.css'
  let { children }: { children?: Snippet } = $props()
</script>

<div class="card sail-elev-card">{@render children?.()}</div>

<style>
  .card { display: flex; flex-direction: column; width: 100%; padding: 20px 22px; gap: 16px; border-radius: 10px; background: var(--sail-bg-surface); }
</style>
