<script lang="ts">
  // Minimal stand-in for c.Toast / Core.Notify (bottom-center, auto-dismiss).
  let { message }: { message: string } = $props()
</script>

{#if message}
  <div class="toast" role="status">{message}</div>
{/if}

<style>
  .toast { position: fixed; left: 50%; bottom: 28px; transform: translateX(-50%); z-index: 50; padding: 9px 16px; border-radius: 8px; background: var(--sail-ink-strong); color: var(--sail-bg-surface); font-size: 12.5px; box-shadow: var(--sail-floating-shadow, var(--sail-modal-shadow)); pointer-events: none; }
</style>
