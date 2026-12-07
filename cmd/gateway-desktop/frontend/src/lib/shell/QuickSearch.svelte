<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { scenario } from '$data/scenario.svelte'
  import { searchRegistry } from '$pages/services/search'
  import ToolSearchRows from '$pages/services/ToolSearchRows.svelte'

  let { hideTrigger = false }: { hideTrigger?: boolean } = $props()

  let query = $state('')
  let visible = $state(false)
  let dialog: HTMLDialogElement
  const results = $derived(searchRegistry(scenario(), query))

  async function open() {
    query = ''
    visible = true
    dialog.showModal()
    await tick()
    dialog.querySelector('input')?.focus()
  }

  onMount(() => {
    window.addEventListener('openquicksearch', open)
    return () => window.removeEventListener('openquicksearch', open)
  })

  function shortcut(event: KeyboardEvent) {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
      event.preventDefault()
      void open()
    }
  }
</script>

<svelte:window onkeydown={shortcut} />
{#if !hideTrigger}
  <button class="trigger" type="button" onclick={open}>
    <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" /></svg>
    <span>{t('services.search.trigger')}</span>
    <kbd class="mono">⌘K</kbd>
  </button>
{/if}

<!-- svelte-ignore a11y_click_events_have_key_events -->
<dialog bind:this={dialog} onclose={() => (visible = false)} aria-label={t('services.search.trigger')} onclick={(event) => { if (event.target === dialog) dialog.close() }}>
  {#if visible}
  <div class="input-wrap">
    <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" /></svg>
    <input type="text" bind:value={query} placeholder={t('services.search.placeholder')} />
    <kbd class="esc mono">ESC</kbd>
  </div>
  <div class="results sail-scroll">
    <ToolSearchRows results={results.tools.slice(0, 10)} compact onselect={() => dialog.close()} />
    {#each results.services.slice(0, 10) as service (service.id)}
      <button type="button" class="service" onclick={() => { route.go(`/app/services/${service.id}`); dialog.close() }}>
        <Icon name="server" size={14} /><span>{service.name}</span><small>{t('nav.services')}</small>
      </button>
    {/each}
    {#if !results.tools.length && !results.services.length}<div class="empty">{t('services.search.no_match')}</div>{/if}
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
  small { color: var(--sail-ink-faint); font-size: var(--sail-text-2xs); }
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
  .service {
    display: flex;
    width: 100%;
    align-items: center;
    gap: var(--sail-space-2);
    padding: var(--sail-space-2) var(--sail-space-3);
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: transparent;
    color: var(--sail-ink-strong);
    font-size: var(--sail-text-sm);
    text-align: left;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .service:hover { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .service:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .service span { flex: 1; }
  .empty { padding: var(--sail-space-8); text-align: center; color: var(--sail-ink-muted); font-size: var(--sail-text-sm); }
</style>
