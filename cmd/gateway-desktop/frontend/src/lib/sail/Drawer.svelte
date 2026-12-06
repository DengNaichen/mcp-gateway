<script lang="ts">
  import type { Snippet } from 'svelte'
  import './sail.css'
  // Right-side sheet (overview ovRenderSlideDrawerShell): backdrop
  // --sail-drawer-backdrop with 12px inset, panel 460 wide, full height.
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
  .backdrop { position: fixed; inset: 0; z-index: 100; display: flex; align-items: stretch; justify-content: flex-end; padding: 12px; background: var(--sail-drawer-backdrop); }
  .backdrop.flush { padding: 0; }
  .panel { display: flex; flex-direction: column; max-width: 100%; height: 100%; overflow: hidden; }
</style>
