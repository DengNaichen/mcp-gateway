<script lang="ts">
  import { runToastAction, toasts } from './toast.svelte.js'
  const visible = $derived(toasts.slice(-3))
</script>

<div class="host" aria-live="polite">
  {#each visible as x (x.key)}
    <div class="toast" data-tone={x.tone}>
      <span role="status">{x.text}</span>
      {#if x.action}<button type="button" onclick={() => runToastAction(x)}>{x.action.label}</button>{/if}
    </div>
  {/each}
</div>

<style>
  .host {
    position: fixed;
    left: var(--sail-space-6);
    right: var(--sail-space-6);
    bottom: var(--sail-space-6);
    z-index: var(--sail-z-toast);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--sail-space-2);
    pointer-events: none;
  }
  .toast {
    max-width: 100%;
    padding: var(--sail-space-2) var(--sail-space-4);
    border-radius: var(--sail-radius-md);
    border: 1px solid var(--sail-navy-border);
    font-size: var(--sail-text-sm);
    font-weight: var(--sail-weight-medium);
    background: var(--sail-navy-bg);
    color: var(--sail-navy-text);
    box-shadow: var(--sail-floating-shadow);
    animation: toast-in var(--sail-duration-normal) var(--sail-ease);
  }
  :global(:root[data-theme="dark"]) .toast {
    background: var(--sail-bg-muted);
    border-color: var(--sail-border-strong);
    color: var(--sail-ink-strong);
  }
  button { pointer-events: auto; margin-left: var(--sail-space-3); padding: 0; border: 0; background: transparent; color: inherit; text-decoration: underline; }
  @keyframes toast-in {
    from { opacity: 0; transform: translateY(6px); }
    to { opacity: 1; transform: translateY(0); }
  }
</style>
