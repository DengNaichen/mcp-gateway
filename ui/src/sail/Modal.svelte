<script lang="ts">
  import type { Snippet } from 'svelte'
  import '../styles/sail.css'
  let { open = $bindable(false), width = 560, padded = true, onclose, children }: { open?: boolean; width?: number; padded?: boolean; onclose?: () => void; children?: Snippet } = $props()
  function close() {
    open = false
    onclose?.()
  }
</script>

<svelte:window onkeydown={(e) => open && e.key === 'Escape' && close()} />

{#if open}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="backdrop" onclick={(e) => e.target === e.currentTarget && close()}>
    <div class="panel sail-modal-surface" class:padded style:width="{width}px" role="dialog" aria-modal="true">
      {@render children?.()}
    </div>
  </div>
{/if}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: var(--sail-z-modal);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: var(--sail-space-6);
    background: var(--sail-modal-backdrop);
  }
  .panel {
    display: flex;
    flex-direction: column;
    max-width: 94%;
    max-height: 88%;
    overflow: hidden;
    animation: modal-in var(--sail-duration-fast) var(--sail-ease);
  }
  .panel.padded { max-width: 92%; padding: var(--sail-space-5); gap: var(--sail-space-4); overflow: auto; }
  @keyframes modal-in {
    from { opacity: 0; transform: scale(0.98); }
    to { opacity: 1; transform: scale(1); }
  }
</style>
