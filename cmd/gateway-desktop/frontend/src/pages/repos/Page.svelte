<script lang="ts">

  import { untrack } from 'svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button, Segmented, SectionHeader, Toggle } from '@mcp-gateway/ui/sail'
  import { scenario } from '$data/scenario.svelte'
  import type { PageProps } from '../index'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import DetailList from './DetailList.svelte'
  import DetailPane from './DetailPane.svelte'
  import HookModal from '$lib/HookModal.svelte'
  import Matrix from './Matrix.svelte'
  import Policy from './Policy.svelte'
  import Toolbar from './Toolbar.svelte'
  import { reposStore } from './store.svelte'
  import { route } from '@mcp-gateway/ui/core/router.svelte'

  let { path }: PageProps = $props()
  const s = $derived(scenario())
  // One store per scenario; building it must not subscribe to its own state.
  const store = $derived.by(() => {
    const id = s
    return untrack(() => reposStore(id))
  })
  let moreMenu = $state<HTMLDetailsElement>()

  function openHookFromMenu() {
    if (moreMenu) moreMenu.open = false
    store.hookOpen = true
  }

  $effect(() => {
    const [encoded] = path
    if (!encoded) return
    const key = new URLSearchParams('repo=' + encoded).get('repo')
    if (key) untrack(() => store.select(key))
    route.go('/app/repos')
  })
</script>

<svelte:window onclick={(event) => { if (moreMenu && !moreMenu.contains(event.target as Node)) moreMenu.open = false }} />

{@render body()}

{#snippet body()}
  {@const sel = store.repoOf(store.selectedKey)}
  <SectionHeader title={t('ops.repos-title')}>
    {#snippet right()}
      <div class="enforce">
        <Toggle checked={store.scopes.enforce} disabled={store.enforcing} label={t('ops.enable-repo-isolation')} onchange={(v) => store.setEnforce(v)} />
        <span class="elabel">{t('ops.enable-repo-isolation')}</span>
      </div>
      <Button variant="primary" disabled={store.busy} onclick={() => store.pickAndBindLocalRepo()}>{store.busy ? t('ops.adding') : t('ops.add-local-repo')}</Button>
      <details class="more" bind:this={moreMenu}>
        <summary class="sail-elev-control" aria-label={t('ops.more-actions-for', t('ops.repos-title'))}>⋯</summary>
        <div class="menu sail-popover-surface">
          <button type="button" onclick={openHookFromMenu}>{t('ops.manual-hook-config')}</button>
        </div>
      </details>
    {/snippet}
  </SectionHeader>

  <div class="bar">
    <Segmented options={[t('ops.matrix-view'), t('ops.single-repo-detail')]} bind:value={store.viewMode} />
    {#if store.viewMode === 0}<Toolbar {store} />{/if}
  </div>

  {#if store.viewMode === 0}
    <Matrix {store} />
  {:else}
    {#key sel?.id ?? '*'}
      <div class="split">
        <DetailList {store} />
        <DetailPane {store} />
      </div>
    {/key}
  {/if}

  <Policy {store} />

  <HookModal bind:open={store.hookOpen} />
  <ConfirmDialog
    open={store.deleteRepo !== null}
    title={t('ops.remove-repo-confirm-title', store.deleteRepo?.name ?? '')}
    body={t('ops.remove-repo-confirm-body')}
    cancelLabel={t('ops.cancel')}
    confirmLabel={t('ops.remove-binding')}
    oncancel={() => (store.deleteRepo = null)}
    onconfirm={async () => { const d = store.deleteRepo; if (d) await store.removeRepo(d.id, d.name) }}
  />
{/snippet}

<style>
  .enforce {
    display: flex;
    align-items: center;
    height: var(--sail-control-h-md);
    gap: var(--sail-space-2);
    padding: 0 var(--sail-space-3);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-subtle);
    border: 1px solid var(--sail-border);
  }
  .elabel { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; }
  .more { position: relative; }
  .more summary {
    display: grid;
    place-items: center;
    width: var(--sail-control-h-md);
    height: var(--sail-control-h-md);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    color: var(--sail-ink-body);
    cursor: pointer;
    list-style: none;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .more summary:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .more summary:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .more summary::-webkit-details-marker { display: none; }
  .menu { position: absolute; right: 0; top: calc(100% + var(--sail-space-1)); z-index: var(--sail-z-dropdown); min-width: 170px; display: flex; flex-direction: column; padding: var(--sail-space-1); }
  .menu button {
    padding: var(--sail-space-1_5) var(--sail-space-3);
    border: 0;
    background: none;
    border-radius: var(--sail-radius-sm);
    color: var(--sail-ink-body);
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    text-align: left;
    white-space: nowrap;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .menu button:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .menu button:focus-visible { outline: none; background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .bar { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-3); }
  .split { display: flex; align-items: flex-start; width: 100%; gap: var(--sail-space-5); }
</style>
