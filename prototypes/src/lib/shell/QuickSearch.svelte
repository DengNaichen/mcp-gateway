<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { t } from '$lib/i18n'
  import Icon from '$lib/Icon.svelte'
  import { route } from '$lib/router.svelte'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { SearchField } from '$lib/sail'
  import { searchRegistry } from '$pages/services/search'
  import ToolSearchRows from '$pages/services/ToolSearchRows.svelte'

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
<button class="trigger" type="button" onclick={open}>
  <span>{t('services.search.trigger')}</span><kbd>⌘K</kbd>
</button>

<!-- svelte-ignore a11y_click_events_have_key_events -->
<dialog bind:this={dialog} onclose={() => (visible = false)} aria-label={t('services.search.trigger')} onclick={(event) => { if (event.target === dialog) dialog.close() }}>
  {#if visible}
  <div class="search"><SearchField bind:value={query} placeholder={t('services.search.placeholder')} /></div>
  <div class="results">
    <ToolSearchRows results={results.tools.slice(0, 10)} onselect={() => dialog.close()} />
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
  .trigger { display: flex; align-items: center; gap: 10px; padding: 6px 9px; border: 1px solid var(--sail-border); border-radius: 6px; background: transparent; color: var(--sail-ink-muted); font-size: 12px; }
  .trigger:hover, .service:hover { background: var(--sail-bg-hover); }
  kbd, small { color: var(--sail-ink-faint); font-size: 11.5px; }
  dialog { width: min(600px, calc(100% - 32px)); max-height: 85vh; margin: 84px auto 0; padding: 0; overflow: hidden; background: var(--sail-bg-surface); color: var(--sail-ink-body); border: 1px solid var(--sail-border); border-radius: 9px; }
  dialog::backdrop { background: var(--sail-modal-backdrop); }
  .search :global(.field) { height: 48px; border-radius: 0; }
  .results { padding: 4px 0; max-height: min(420px, calc(85vh - 48px)); overflow-y: auto; }
  .service { display: flex; width: 100%; align-items: center; gap: 8px; padding: 9px 14px; border: 0; background: transparent; color: var(--sail-ink-strong); text-align: left; }
  .service span { flex: 1; }
  .empty { padding: 20px; color: var(--sail-ink-muted); }
</style>
