<script lang="ts">
  import type { Snippet } from 'svelte'
  import '../styles/sail.css'
  let { open = $bindable(false), width = 460, flush = false, onclose, children }: { open?: boolean; width?: number; flush?: boolean; onclose?: () => void; children?: Snippet } = $props()
  function close() {
    open = false
    onclose?.()
  }
</script>

<svelte:window onkeydown={(e) => open && e.key === 'Escape' && close()} />

{#if open}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="backdrop" class:flush onclick={(e) => e.target === e.currentTarget && close()}>
    <div class="panel sail-modal-surface" style:width="{width}px" role="dialog" aria-modal="true">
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
    align-items: stretch;
    justify-content: flex-end;
    padding: var(--sail-space-3);
    background: var(--sail-drawer-backdrop);
  }
  .backdrop.flush { padding: 0; }
  .backdrop.flush .panel { border-radius: 0; border-right: 0; border-top: 0; border-bottom: 0; }
  .panel {
    display: flex;
    flex-direction: column;
    max-width: 100%;
    height: 100%;
    overflow: hidden;
    animation: drawer-in var(--sail-duration-normal) var(--sail-ease);
  }
  @keyframes drawer-in {
    from { opacity: 0; transform: translateX(12px); }
    to { opacity: 1; transform: translateX(0); }
  }
</style>
