<script lang="ts">
  // Toast host (mygo buildToasts): above the prototype controls, gap 8, Row padding 10/16, radius 8,
  // theme.Inverse fill (navy; bg-muted in dark), 200ms fade in.
  import { runToastAction, toasts } from './toast.svelte'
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
  .host { position: fixed; left: 24px; right: 24px; bottom: 66px; z-index: 400; display: flex; flex-direction: column; align-items: center; gap: 8px; pointer-events: none; }
  .toast { max-width: 100%; padding: 10px 16px; border-radius: 8px; font-size: 13.5px; background: var(--sail-navy-bg); color: var(--sail-navy-text); box-shadow: 0 6px 20px 0 rgb(0 0 0 / 0.25); animation: toast-in 200ms ease-out; }
  :global(:root[data-theme="dark"]) .toast { background: var(--sail-bg-muted); color: var(--sail-ink-strong); }
  button { pointer-events: auto; margin-left: 12px; padding: 0; border: 0; background: transparent; color: inherit; text-decoration: underline; }
  @keyframes toast-in { from { opacity: 0; } to { opacity: 1; } }
</style>
