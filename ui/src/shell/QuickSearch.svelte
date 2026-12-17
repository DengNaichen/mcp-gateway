<script lang="ts">
  import { tick, type Snippet } from 'svelte'
  import { hasShortcutModifier, shortcutLabel } from './shortcuts.js'

  let { label, placeholder, platform = '', hideTrigger = false, results }: {
    label: string
    placeholder: string
    platform?: string
    hideTrigger?: boolean
    results: Snippet<[query: string, close: () => void]>
  } = $props()

  let query = $state('')
  let visible = $state(false)
  let dialog: HTMLDialogElement

  export async function open() {
    query = ''
    visible = true
    dialog.showModal()
    await tick()
    dialog.querySelector('input')?.focus()
  }

  function shortcut(event: KeyboardEvent) {
    if (hasShortcutModifier(platform, event) && !event.shiftKey && event.key.toLowerCase() === 'k') {
      event.preventDefault()
      void open()
    }
  }
</script>

<svelte:window onkeydown={shortcut} />
{#if !hideTrigger}
  <button class="trigger" type="button" onclick={open}>
    <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" /></svg>
    <span>{label}</span>
    <kbd class="mono">{shortcutLabel(platform, 'K')}</kbd>
  </button>
{/if}

<!-- svelte-ignore a11y_click_events_have_key_events -->
<dialog bind:this={dialog} onclose={() => (visible = false)} aria-label={label} onclick={(event) => { if (event.target === dialog) dialog.close() }}>
  {#if visible}
  <div class="input-wrap">
    <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" /></svg>
    <input type="text" bind:value={query} placeholder={placeholder} />
    <kbd class="esc mono">ESC</kbd>
  </div>
  <div class="results sail-scroll">
    {@render results(query, () => dialog.close())}
  </div>
  {/if}
</dialog>

<style>
  .trigger {
    display: inline-flex;
    align-items: center;
    gap: var(--sail-space-2);
    height: var(--sail-control-h-sm);
    padding: 0 var(--sail-space-3);
    border: 1px solid var(--sail-border);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-subtle);
    color: var(--sail-ink-muted);
    font-size: var(--sail-text-xs);
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .trigger:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  kbd {
    padding: 2px 5px;
    border-radius: var(--sail-radius-xs);
    background: var(--sail-bg-muted);
    border: 1px solid var(--sail-border);
    color: var(--sail-ink-faint);
    font-size: var(--sail-text-2xs);
    line-height: var(--sail-leading-none);
  }
  dialog {
    width: min(560px, calc(100% - 32px));
    max-height: 85vh;
    margin: 12vh auto 0;
    padding: 0;
    overflow: hidden;
    background: var(--sail-bg-surface);
    color: var(--sail-ink-body);
    border: 1px solid var(--sail-border);
    border-radius: var(--sail-radius-lg);
    box-shadow: var(--sail-modal-shadow);
  }
  dialog::backdrop { background: var(--sail-modal-backdrop); }
  .input-wrap {
    display: flex;
    align-items: center;
    gap: var(--sail-space-3);
    padding: var(--sail-space-3) var(--sail-space-4);
    border-bottom: 1px solid var(--sail-divider);
    color: var(--sail-ink-faint);
  }
  .input-wrap svg { flex-shrink: 0; }
  .input-wrap input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: none;
    background: transparent;
    font-size: var(--sail-text-md);
    color: var(--sail-ink-strong);
  }
  .input-wrap input::placeholder { color: var(--sail-ink-faint); }
  .results { padding: var(--sail-space-1_5); max-height: min(360px, calc(85vh - 52px)); overflow-y: auto; }
</style>
