<script lang="ts">
  import { toast } from './notify.svelte'
</script>

{#if toast.text}
  <div class="toast sail-modal-surface" role="status">{toast.text}</div>
{/if}

<style>
  .toast { position: fixed; right: 24px; bottom: 56px; z-index: 200; max-width: 420px; padding: 10px 14px; font-size: 12.5px; color: var(--sail-ink-strong); }
</style>
