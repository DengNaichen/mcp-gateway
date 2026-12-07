<script lang="ts">
  // matrix_toolbar.go: "Service columns (n/m)" button + customize-columns popover.
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Checkbox } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import RegistryIcon from '$lib/RegistryIcon.svelte'
  import { reorderIDs, shiftID } from './order'
  import type { ReposStore } from './store.svelte'

  let { store, dragSvc = $bindable(''), onlayout }: { store: ReposStore; dragSvc?: string; onlayout?: () => void } = $props()
  const ordered = $derived(store.orderedServers)
  let over = $state('')

  const ids = () => ordered.all.map((x) => x.id)
  function order(next: string[] | null) { if (next) store.setMatrix({ service_order: next }) }
  function setHidden(id: string, shown: boolean) {
    const next = store.hidden.filter((h) => h !== id)
    if (!shown) next.push(id)
    store.setMatrix({ service_order: ids(), hidden: next })
  }
  function onlyUsed() { store.setMatrix({ service_order: ids(), hidden: ordered.all.filter((x) => store.usage(x.id) === 0).map((x) => x.id) }) }
  function showAll() { store.setMatrix({ service_order: ids(), hidden: [] }) }
</script>

{#if ordered.all.length > 0}
  {@const label = t('ops.matrix-service-columns', ordered.visible.length, ordered.all.length)}
  <div class="anchor">
    <button class="btn" class:open={store.columnsOpen} type="button" aria-label={label} onclick={() => (store.columnsOpen = !store.columnsOpen)}>
      <svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><rect x="2" y="2.5" width="12" height="11" rx="2" /><path d="M6.2 2.5v11M10 2.5v11" /></svg>
      <span class="lbl tnum">{label}</span>
    </button>

    {#if store.columnsOpen}
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="scrim" onclick={() => (store.columnsOpen = false)}></div>
      <div class="pop sail-popover-surface">
        <div class="phead">
          <span class="ptitle">{t('ops.matrix-customize-columns')}</span>
          <div class="quick">
            <button class="link" type="button" onclick={onlyUsed}>{t('ops.matrix-only-used')}</button>
            <button class="link" type="button" onclick={showAll}>{t('ops.matrix-show-all')}</button>
          </div>
        </div>
        <div class="plist">
          {#each ordered.all as sv, idx (sv.id)}
            {@const usage = store.usage(sv.id)}
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <div
              class="prow" class:over={over === sv.id && dragSvc !== sv.id}
              draggable="true"
              ondragstart={(e) => { dragSvc = sv.id; e.dataTransfer?.setData('text/plain', sv.id) }}
              ondragend={() => { dragSvc = ''; over = '' }}
              ondragover={(e) => { if (dragSvc) { e.preventDefault(); over = sv.id } }}
              ondragleave={() => (over = '')}
              ondrop={(e) => { e.preventDefault(); order(reorderIDs(ids(), dragSvc, sv.id)); dragSvc = ''; over = '' }}
            >
              <svg class="grip" viewBox="0 0 12 12" width="11" height="11" fill="currentColor"><circle cx="4" cy="2.5" r="1" /><circle cx="8" cy="2.5" r="1" /><circle cx="4" cy="6" r="1" /><circle cx="8" cy="6" r="1" /><circle cx="4" cy="9.5" r="1" /><circle cx="8" cy="9.5" r="1" /></svg>
              <Checkbox checked={!store.hidden.includes(sv.id)} label={sv.name} onchange={(v) => setHidden(sv.id, v)} />
              <RegistryIcon id={sv.id} name={sv.name} compact glyph="server" />
              <span class="name ellipsis" title={sv.name}>{sv.name}</span>
              <span class="usage tnum">{usage > 0 ? t('ops.matrix-usage-repos', usage) : t('ops.matrix-usage-unused')}</span>
              <button class="tiny" type="button" disabled={idx === 0} aria-label={t('ops.matrix-move-service-up', sv.name)} onclick={() => order(shiftID(ids(), sv.id, -1))}>↑</button>
              <button class="tiny" type="button" disabled={idx === ordered.all.length - 1} aria-label={t('ops.matrix-move-service-down', sv.name)} onclick={() => order(shiftID(ids(), sv.id, 1))}>↓</button>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  </div>
{/if}

<style>
  .anchor { position: relative; flex-shrink: 0; }
  .btn {
    display: inline-flex;
    align-items: center;
    height: var(--sail-control-h-sm);
    padding: 0 var(--sail-space-3);
    gap: var(--sail-space-1_5);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    border: 1px solid var(--sail-border);
    color: var(--sail-ink-body);
    transition: background-color var(--sail-duration-fast) var(--sail-ease), border-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .btn:hover { background: var(--sail-bg-hover); border-color: var(--sail-border-strong); color: var(--sail-ink-strong); }
  .btn:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .btn.open { background: var(--sail-accent-soft); border-color: var(--sail-accent-border); color: var(--sail-accent); }
  .lbl { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); white-space: nowrap; }
  .scrim { position: fixed; inset: 0; z-index: var(--sail-z-dropdown); }
  .pop { position: absolute; z-index: calc(var(--sail-z-dropdown) + 1); top: calc(100% + var(--sail-space-1_5)); right: 0; width: 304px; overflow: hidden; }
  .phead { display: flex; align-items: center; justify-content: space-between; gap: var(--sail-space-2); padding: var(--sail-space-2) var(--sail-space-3); background: var(--sail-bg-subtle); border-bottom: 1px solid var(--sail-divider); }
  .ptitle { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); white-space: nowrap; }
  .quick { display: flex; align-items: center; gap: var(--sail-space-2); flex-shrink: 0; }
  .link {
    padding: 2px var(--sail-space-1);
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    font-size: var(--sail-text-2xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-accent);
    white-space: nowrap;
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .link:hover { background: var(--sail-bg-hover); }
  .link:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .plist { max-height: 300px; overflow-y: auto; padding: var(--sail-space-1); display: flex; flex-direction: column; gap: 2px; }
  .prow { display: flex; align-items: center; padding: var(--sail-space-1_5) var(--sail-space-2); gap: var(--sail-space-2); border-radius: var(--sail-radius-sm); transition: background-color var(--sail-duration-fast) var(--sail-ease); }
  .prow:hover { background: var(--sail-bg-hover); }
  .prow.over { box-shadow: inset 0 2px 0 var(--sail-accent); }
  .grip { color: var(--sail-ink-faint); flex-shrink: 0; }
  .name { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .usage { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); flex-shrink: 0; white-space: nowrap; }
  .tiny {
    width: 20px;
    height: 20px;
    padding: 0;
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    font-size: var(--sail-text-2xs);
    color: var(--sail-ink-muted);
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .tiny:hover:not(:disabled) { background: var(--sail-bg-muted); color: var(--sail-ink-strong); }
  .tiny:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .tiny:disabled { color: var(--sail-ink-faint); cursor: default; }
</style>
