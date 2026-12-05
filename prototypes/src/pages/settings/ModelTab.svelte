<script lang="ts">
  // settings/model.go renderModel: empty state, keychain warning, profile list, active parameters.
  import { Badge, Button, AlertBox, EmptyState, QuietStatus } from '$lib/sail'
  import { t } from '$lib/i18n'
  import type { ModelProfile } from '$lib/mock/types'
  import Group from './Group.svelte'
  import Row from './Row.svelte'
  import MonoValue from './MonoValue.svelte'
  import { displayEndpoint, endpointLabel } from './lib'

  let { profiles, credentialsPersistent, activating, onedit, onactivate }: {
    profiles: ModelProfile[]
    credentialsPersistent: boolean
    activating: string
    onedit: (p: ModelProfile | null) => void
    onactivate: (p: ModelProfile) => void
  } = $props()

  const anyKey = $derived(profiles.some((p) => p.key_configured))
  const busy = $derived(activating !== '')
  const active = $derived(profiles.filter((p) => p.active))
</script>

{#if profiles.length === 0}
  <div class="empty">
    <span class="gt">{t('settings.model.section')}</span>
    <EmptyState title={t('settings.model.empty_title')} description={t('settings.model.empty_desc')} actionLabel={t('settings.model.empty_action')} onaction={() => onedit(null)} />
  </div>
{:else}
  {#if !credentialsPersistent && anyKey}
    <AlertBox tone="warning" detail={t('settings.model.keychain_warning')} />
  {/if}
  <Group title={t('settings.model.section')}>
    {#snippet right()}<Button size="sm" onclick={() => onedit(null)}>＋ {t('settings.model.add')}</Button>{/snippet}
    {#each profiles as p, i (p.id)}
      <div class="prow" class:first={i === 0}>
        <button class="radio" class:on={p.active || activating === p.id} type="button" aria-label={t('settings.model.activate')} title={p.active ? undefined : t('settings.model.activate')}
          disabled={busy && !p.active} style:cursor={p.active ? 'default' : 'pointer'} onclick={() => !p.active && !busy && onactivate(p)}>
          {#if p.active}<span class="dot"></span>{/if}
        </button>
        <div class="col">
          <div class="name">
            <span class="model" title={p.model}>{p.model}</span>
            {#if p.active}<Badge tone="accent" label={t('settings.model.current')} />{/if}
          </div>
          <span class="mono url" title={displayEndpoint(p.base_url)}>{endpointLabel(p.base_url)}</span>
        </div>
        <div class="acts">
          {#if !p.key_configured}
            <QuietStatus label={t('settings.model.key.none')} dotColor="var(--sail-ink-faint)" textColor="var(--sail-ink-muted)" />
          {:else if credentialsPersistent}
            <QuietStatus label={t('settings.model.key.saved')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-muted)" />
          {:else}
            <QuietStatus label={t('settings.model.key.memory')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-warning-ink)" />
          {/if}
          <Button size="sm" onclick={() => onedit(p)}>{t('settings.model.edit')}</Button>
        </div>
      </div>
    {/each}
  </Group>
  {#each active as p (p.id)}
    <Group title={t('settings.model.params')}>
      <Row first label={t('settings.model.timeout')}>
        {#snippet right()}<MonoValue value={t('settings.model.timeout_value', p.timeout_seconds)} />{/snippet}
      </Row>
      <Row label={t('settings.model.max_tools')} hint={t('settings.model.max_tools_hint')}>
        {#snippet right()}<MonoValue value={String(p.max_tools)} />{/snippet}
      </Row>
    </Group>
  {/each}
{/if}

<style>
  .empty { display: flex; flex-direction: column; width: 100%; gap: 8px; }
  .gt { font-size: 13px; font-weight: 600; color: var(--sail-ink-strong); }
  .prow { display: flex; align-items: center; width: 100%; min-height: 56px; padding: 10px 16px; gap: 12px; border-top: 1px solid var(--sail-divider); }
  .prow.first { border-top: 0; }
  .radio { display: flex; align-items: center; justify-content: center; width: 18px; height: 18px; padding: 0; flex-shrink: 0; border-radius: 9px; background: var(--sail-bg-control); border: 1.5px solid var(--sail-border-strong); }
  .radio:hover:not(.on):not(:disabled) { border-color: var(--sail-ink-muted); }
  .radio.on { border-color: var(--sail-accent); }
  .radio:disabled { opacity: 0.5; cursor: default; }
  .dot { width: 8px; height: 8px; border-radius: 4px; background: var(--sail-accent); }
  .col { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .name { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .model { flex: 0 1 auto; min-width: 0; font-size: 13px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .name :global(.badge) { flex-shrink: 0; }
  .url { font-size: 11.5px; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .acts { display: flex; align-items: center; flex-shrink: 0; gap: 10px; }
</style>
