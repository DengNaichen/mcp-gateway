<script lang="ts">
  import { toasts } from './toast.svelte'
</script>

<div class="host" aria-live="polite">
  {#each toasts as toast (toast.id)}
    <div class="toast">{toast.text}</div>
  {/each}
</div>

<style>
  .host { position: fixed; left: 0; right: 0; bottom: 56px; z-index: 300; display: flex; flex-direction: column; align-items: center; gap: 8px; pointer-events: none; }
  .toast { padding: 9px 16px; border-radius: 8px; background: var(--sail-navy-bg); border: 1px solid var(--sail-navy-border); color: var(--sail-navy-text); font-size: 12.5px; box-shadow: var(--sail-floating-shadow); }
</style>
