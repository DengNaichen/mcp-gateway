<script lang="ts">
  import type { Snippet } from 'svelte'
  import './sail.css'
  // Dialog: backdrop --sail-modal-backdrop, padding 24, centered panel
  // (Go widths: 500 install, 560 verify, 580 profile, 600-700 services/hook).
  // padded = panel Padding(22)+Gap(14); otherwise the panel clips and the
  // content owns its own header/footer padding (verify/profile dialogs).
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
  .backdrop { position: fixed; inset: 0; z-index: 100; display: flex; align-items: center; justify-content: center; padding: 24px; background: var(--sail-modal-backdrop); }
  .panel { display: flex; flex-direction: column; max-width: 94%; max-height: 88%; overflow: hidden; }
  .panel.padded { max-width: 92%; padding: 22px; gap: 14px; overflow: auto; }
</style>
