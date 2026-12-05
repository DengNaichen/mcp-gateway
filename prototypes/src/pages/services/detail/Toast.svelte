<script lang="ts">
  // c.Toast stand-in: bottom-center transient message.
  import { toasts } from './store.svelte'
</script>

<div class="stack">
  {#each toasts.list as x (x.id)}
    <div class="toast">{x.msg}</div>
  {/each}
</div>

<style>
  .stack { position: fixed; left: 50%; bottom: 56px; transform: translateX(-50%); z-index: 200; display: flex; flex-direction: column; align-items: center; gap: 8px; pointer-events: none; }
  .toast { padding: 9px 16px; border-radius: 8px; background: var(--sail-navy-bg); border: 1px solid var(--sail-navy-border); color: var(--sail-navy-text); font-size: 12.5px; box-shadow: var(--sail-floating-shadow); max-width: 560px; }
</style>
