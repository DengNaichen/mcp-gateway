<script lang="ts">
  // Repository bindings (cmd/gateway-desktop/internal/repos): matrix view +
  // single-repo detail, extra deny/approve rules, manual hook dialog.
  import { untrack } from 'svelte'
  import { t } from '$lib/i18n'
  import { Button, Segmented, SectionHeader, Toggle } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
  import type { PageProps } from '../index'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import DetailList from './DetailList.svelte'
  import DetailPane from './DetailPane.svelte'
  import HookModal from './HookModal.svelte'
  import Matrix from './Matrix.svelte'
  import Policy from './Policy.svelte'
  import Toolbar from './Toolbar.svelte'
  import { ReposStore } from './store.svelte'

  let {}: PageProps = $props()
  const s = $derived(scenario())
  // One store per scenario; building it must not subscribe to its own state.
  const store = $derived.by(() => {
    const id = s
    return untrack(() => new ReposStore(id))
  })
</script>

{@render body()}

{#snippet body()}
  {@const sel = store.repoOf(store.selectedKey)}
  <SectionHeader title={t('ops.repos-title')}>
    {#snippet right()}
      <div class="enforce">
        <Toggle checked={store.scopes.enforce} label={t('ops.enable-repo-isolation')} onchange={(v) => store.setEnforce(v)} />
        <span class="elabel">{t('ops.enable-repo-isolation')}</span>
      </div>
      <Button onclick={() => (store.hookOpen = true)}>{t('ops.manual-hook-config')}</Button>
      <Button variant="primary" disabled={store.busy} onclick={() => store.pickAndBindLocalRepo()}>{store.busy ? t('ops.adding') : t('ops.add-local-repo')}</Button>
    {/snippet}
  </SectionHeader>

  <div class="bar">
    <Segmented options={[t('ops.matrix-view'), t('ops.single-repo-detail')]} bind:value={store.viewMode} />
    {#if store.viewMode === 0}<Toolbar {store} />{/if}
  </div>

  {#if store.viewMode === 0}
    <Matrix {store} />
    <Policy {store} />
  {:else}
    {#key sel?.id ?? '*'}
      <div class="split">
        <DetailList {store} />
        <DetailPane {store} />
      </div>
    {/key}
  {/if}

  <HookModal bind:open={store.hookOpen} {s} hookBinPath={store.scopes.hook_bin_path} onnotify={(m) => store.notify(m)} />
  <ConfirmDialog
    open={store.deleteRepo !== null}
    title={t('ops.remove-repo-confirm-title', store.deleteRepo?.name ?? '')}
    body={t('ops.remove-repo-confirm-body')}
    cancelLabel={t('ops.cancel')}
    confirmLabel={t('ops.remove-binding')}
    onconfirm={() => { const d = store.deleteRepo; if (d) store.removeRepo(d.id, d.name) }}
  />
  {#if store.toast}<div class="toast">{store.toast}</div>{/if}
{/snippet}

<style>
  .enforce { display: flex; align-items: center; gap: 8px; padding: 4px 10px; border-radius: 6px; background: var(--sail-bg-subtle); }
  .elabel { font-size: 12.5px; font-weight: 500; color: var(--sail-ink-strong); white-space: nowrap; }
  .bar { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 12px; }
  .split { display: flex; align-items: flex-start; width: 100%; gap: 22px; }
  .toast { position: fixed; z-index: 200; left: 50%; bottom: 56px; transform: translateX(-50%); padding: 9px 16px; border-radius: 8px; background: var(--sail-navy-bg); color: var(--sail-navy-text); font-size: 12.5px; box-shadow: var(--sail-floating-shadow); }
</style>
