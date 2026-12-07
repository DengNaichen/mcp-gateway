<script lang="ts">
  // renderMarketInstallModal: 500px dialog with the item's required / optional inputs.
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { AlertBox, Button, Modal, TextInput } from '@mcp-gateway/ui/sail'
  import { scenario } from '$data/scenario.svelte'
  import Chip from './Chip.svelte'
  import RegistryIcon from '$lib/RegistryIcon.svelte'
  import { confirmModal, mk, runsLabel } from './state.svelte'

  const item = $derived(mk.modalItem)
  const target = $derived(
    !item ? '' : item.transport === 'stdio' ? `${item.command ?? ''} ${(item.args ?? []).join(' ')}`.trim() : (item.endpoint ?? ''),
  )
  const busy = $derived(item !== null && mk.installingId === item.id)
</script>

<Modal bind:open={mk.showModal} width={500}>
  {#if item}
    <div class="head">
      <div class="who">
        <RegistryIcon id={item.id} name={item.title} iconUrl={item.icon} --service-initial-size="var(--sail-text-sm)" />
        <div class="names">
          <span class="title">{t('market.modal.title', item.title)}</span>
          <span class="sub">{item.publisher} · {runsLabel(item.runs)}</span>
        </div>
      </div>
      <Button size="sm" onclick={() => (mk.showModal = false)}>{t('common.close')}</Button>
    </div>

    <div class="target"><span class="mono">{target}</span></div>

    {#if mk.modalErr}
      <AlertBox tone="danger" title={t('market.modal.error_title')} detail={mk.modalErr} />
    {/if}

    {#each item.inputs ?? [] as inp (inp.key)}
      <div class="field">
        <div class="between">
          <span class="lbl">{inp.label}{inp.required ? ' *' : ''}</span>
          <Chip label={inp.where} />
        </div>
        <TextInput
          mono
          type={inp.secret ? 'password' : 'text'}
          placeholder={inp.placeholder ?? ''}
          value={mk.modalInputs[inp.key] ?? ''}
          oninput={(e) => (mk.modalInputs[inp.key] = (e.currentTarget as HTMLInputElement).value)}
        />
        {#if inp.description}<span class="desc">{inp.description}</span>{/if}
      </div>
    {/each}

    <div class="foot">
      <Button disabled={mk.installingId !== ''} onclick={() => (mk.showModal = false)}>{t('common.cancel')}</Button>
      <Button variant="primary" disabled={mk.installingId !== ''} onclick={() => confirmModal(scenario())}>{busy ? t('common.adding') : t('market.modal.confirm')}</Button>
    </div>
  {/if}
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-3); }
  .who { display: flex; align-items: center; gap: var(--sail-space-3); flex: 1 1 0; min-width: 0; }
  .names { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .sub { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .target { width: 100%; padding: var(--sail-space-2) var(--sail-space-3); border-radius: var(--sail-radius-sm); background: var(--sail-bg-subtle); border: 1px solid var(--sail-border); overflow: hidden; }
  .target .mono { display: block; font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .field { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-1_5); }
  .between { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .lbl { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-body); }
  .desc { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); }
  .foot { display: flex; align-items: center; justify-content: flex-end; gap: var(--sail-space-2); width: 100%; }
</style>
