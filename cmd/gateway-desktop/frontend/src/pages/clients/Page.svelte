<script lang="ts">

  import { untrack } from 'svelte'
  import { clientSession, refreshClients } from './state.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { clientIcon } from '$lib/clientIcons'
  import { scenario } from '$data/scenario.svelte'
  import {
    geminiCommand, showGemini, changeClients, clientAgents, clientVerificationPrompt, revealClient,
    type ClientsSnapshot, type ConfigAction, type PluginAction,
  } from '$data/clients'
  import { AlertBox, Button, FlushCard, Modal, Spinner } from '@mcp-gateway/ui/sail'
  import type { PageProps } from '../index'
  import { platformPreferences } from '$data/settings'
  import CliCard from './CliCard.svelte'
  import GeminiGuide from './GeminiGuide.svelte'
  import HookModal from '$lib/HookModal.svelte'
  import LegacyRow from './LegacyRow.svelte'
  import PluginRow from './PluginRow.svelte'
  import VerifyModal from './VerifyModal.svelte'
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'

  let { path: _path }: PageProps = $props()

  const st = $derived.by(() => {
    const sc = scenario()
    return untrack(() => clientSession(sc))
  })
  const snap = $derived(st.snapshot)
  $effect(() => {
    const sc = scenario()
    if (st.snapshot.loaded === false && !st.refreshing && st.busyKey === '') {
      void refreshClients(sc).catch((e) => { st.pluginError = String(e) })
    }
  })
  let verifyOpen = $state(false)
  let verifyId = $state('')
  let hookOpen = $state(false)
  let hookIdx = $state(1)
  let geminiOpen = $state(false)
  let inspectedLocation = $state<{ kind: 'plugin' | 'config'; id: string; path: string } | null>(null)
  let pendingDanger = $state<{ kind: 'plugin' | 'config'; id: string; name: string; action: 'remove' | 'revoke' } | null>(null)
  let confirmingDanger = $state(false)
  const geminiIcon = clientIcon('gemini')
  const gatewayName = $derived(snap.slug === 'mcp-gateway-dev' ? 'MCP Gateway Dev' : 'MCP Gateway')

  const installedCount = $derived(snap.plugins.filter((p) => p.state === 'client.state.installed' || p.state === t('client.state.installed')).length)
  const legacyMap = $derived(new Map(snap.configs.map((c) => [c.id, c])))
  const verifyName = $derived(clientAgents.find((a) => a.id === verifyId)?.name ?? verifyId)

  type Kind = 'plugin' | 'config' | 'refresh' | 'updates'
  function keyFor(kind: Kind, id: string, action: string) {
    return id ? `${kind}:${id}:${action}` : kind
  }
  async function run(kind: Kind, id = '', action = '', successToast = '') {
    const current = st
    if (current.busyKey !== '') return
    current.busyKey = keyFor(kind, id, action)
    try {
      current.snapshot = await changeClients($state.snapshot(current.snapshot) as ClientsSnapshot, kind, id, action)
      current.configError = ''
      current.pluginError = ''
      if (successToast) toast(successToast)
    } catch (cause) {
      if (kind === 'config') current.configError = String(cause)
      else current.pluginError = String(cause)
    } finally { current.busyKey = '' }
  }
  const pluginToast: Record<PluginAction, string> = {
    install: 'ops.plugin-installed', update: 'ops.plugin-updated', remove: 'ops.plugin-removed',
  }
  const configToast: Record<ConfigAction, string> = {
    write: 'ops.config-written', update: 'ops.config-updated', revoke: 'ops.config-revoked',
  }
  const runPlugin = (id: string, name: string, action: PluginAction) => {
    if (action === 'remove') {
      pendingDanger = { kind: 'plugin', id, name, action: 'remove' }
      return
    }
    return run('plugin', id, action, t(pluginToast[action]))
  }
  const runConfig = (id: string, name: string, action: ConfigAction) => {
    if (action === 'revoke') {
      pendingDanger = { kind: 'config', id, name, action: 'revoke' }
      return
    }
    return run('config', id, action, t(configToast[action]))
  }
  async function confirmDangerAction() {
    if (!pendingDanger || confirmingDanger) return
    confirmingDanger = true
    const target = pendingDanger
    try {
      if (target.kind === 'plugin') {
        await run('plugin', target.id, 'remove', t(pluginToast.remove))
      } else {
        await run('config', target.id, 'revoke', t(configToast.revoke))
      }
      pendingDanger = null
    } finally {
      confirmingDanger = false
    }
  }
  function openConfigLocation(loc: { id: string; path: string }) {
    void revealClient(loc.id, loc.path).catch((e) => toast(String(e), 'danger'))
  }

  function openHook(id: string) {
    hookIdx = Math.max(0, clientAgents.findIndex((a) => a.id === id))
    hookOpen = true
  }
  function openVerify(id: string) {
    verifyId = id
    verifyOpen = true
  }
  function copyPrompt(id: string, name: string) {
    void copyWithToast(clientVerificationPrompt(snap, id), t('ops.copied-verify-prompt-for', name))
  }
</script>

<div class="head">
  <div class="left">
    <div class="titles">
      <h1>{t('ops.clients-title')}</h1>
      {#if snap.pluginsAvailable && snap.plugins.length > 0}
        <span class="count tnum">{t('ops.plugins-installed-count', installedCount, snap.plugins.length)}</span>
      {/if}
    </div>
  </div>
  <div class="right">
    <span class="endpoint mono ellipsis">{snap.slug} · {snap.endpoint}</span>
    {#if snap.pluginsAvailable && snap.supportsReleaseUpdates}
      <Button size="sm" loading={st.busyKey === 'updates'} disabled={st.busyKey !== '' && st.busyKey !== 'updates'} onclick={() => run('updates')}>{t('ops.check-plugin-updates')}</Button>
    {:else}
      <Button size="sm" loading={st.busyKey === 'refresh'} disabled={st.busyKey !== '' && st.busyKey !== 'refresh'} onclick={() => run('refresh')}>{t('ops.refresh-status')}</Button>
    {/if}
  </div>
</div>

{#if st.pluginError}
  <AlertBox
    tone="danger"
    title={t('ops.plugin-action-failed')}
    detail={st.pluginError}
    actionLabel={inspectedLocation?.kind === 'plugin' && inspectedLocation.path ? t('ops.open-config-location') : ''}
    onaction={() => inspectedLocation && openConfigLocation(inspectedLocation)}
  />
{/if}
{#if st.configError}
  <AlertBox
    tone="danger"
    title={t('ops.config-action-failed')}
    detail={st.configError}
    actionLabel={inspectedLocation?.kind === 'config' && inspectedLocation.path ? t('ops.open-config-location') : ''}
    onaction={() => inspectedLocation && openConfigLocation(inspectedLocation)}
  />
{/if}

<FlushCard>
  {#if snap.loaded === false}
    <div class="loading-row"><Spinner size={14} label={t('ops.loading')} /><span>{t('ops.loading')}</span></div>
  {:else if snap.pluginsAvailable}
    {#each snap.plugins as row, i (row.id)}
      <PluginRow
        {row}
        legacy={legacyMap.get(row.id)}
        busyKey={st.busyKey}
        divider={i > 0}
        onplugin={(a) => runPlugin(row.id, row.name, a)}
        onconfig={(a) => runConfig(row.id, row.name, a)}
        onverify={() => openVerify(row.id)}
        oncopyprompt={() => copyPrompt(row.id, row.name)}
        onhook={() => openHook(row.id)}
        oninspect={() => { st.pluginError = t('ops.client-error-detail', row.name, row.detail ?? ''); inspectedLocation = { kind: 'plugin', id: row.id, path: row.path } }}
      />
    {/each}
  {:else}
    {#each snap.configs as row, i (row.id)}
      <LegacyRow
        {row}
        busyKey={st.busyKey}
        divider={i > 0}
        onconfig={(a) => runConfig(row.id, row.name, a)}
        onhook={() => openHook(row.id)}
        oninspect={() => { st.configError = t('ops.client-error-detail', row.name, row.detail); inspectedLocation = { kind: 'config', id: row.id, path: row.path } }}
      />
    {/each}
  {/if}
  {#if showGemini(snap)}<div class="gemini-row" class:divided={(snap.pluginsAvailable ? snap.plugins.length : snap.configs.length) > 0}>
    <div class="gemini-identity">
      {#if geminiIcon}<span class="gemini-icon" aria-hidden="true">{@html geminiIcon}</span>{/if}
      <span class="gemini-name">Gemini for Mac</span>
    </div>
    <div class="gemini-actions">
      <Button size="sm" onclick={() => (geminiOpen = true)}>{t('ops.gemini-setup')}</Button>
      {#if snap.pluginsAvailable}<span class="more-spacer" aria-hidden="true"></span>{/if}
    </div>
  </div>
{/if}</FlushCard>

<CliCard cli={snap.cli} windows={platformPreferences().platform.startsWith('windows/')} loaded={snap.loaded !== false} />

<VerifyModal bind:open={verifyOpen} clientName={verifyName} prompt={clientVerificationPrompt(snap, verifyId)} />
<HookModal bind:open={hookOpen} bind:agentIdx={hookIdx} />
<GeminiGuide bind:open={geminiOpen} command={geminiCommand(snap)} name={gatewayName} />

<Modal open={pendingDanger !== null} width={440} onclose={() => { if (!confirmingDanger) pendingDanger = null }}>
  {#if pendingDanger}
    <span class="confirm-title">
      {pendingDanger.action === 'remove'
        ? t('ops.remove-plugin-confirm-title', pendingDanger.name)
        : t('ops.revoke-config-confirm-title', pendingDanger.name)}
    </span>
    <span class="confirm-body">
      {pendingDanger.action === 'remove'
        ? t('ops.remove-plugin-confirm-body')
        : t('ops.revoke-config-confirm-body')}
    </span>
    <div class="confirm-foot">
      <Button disabled={confirmingDanger} onclick={() => (pendingDanger = null)}>{t('ops.cancel')}</Button>
      <Button variant="danger" loading={confirmingDanger} onclick={confirmDangerAction}>
        {pendingDanger.action === 'remove' ? t('ops.remove-plugin') : t('ops.revoke-config')}
      </Button>
    </div>
  {/if}
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-4); }
  .left { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1); }
  .titles { display: flex; align-items: baseline; gap: var(--sail-space-3); }
  h1 {
    margin: 0;
    font-family: var(--sail-font-display);
    font-size: var(--sail-text-xl);
    font-weight: var(--sail-weight-semibold);
    line-height: var(--sail-leading-tight);
    letter-spacing: var(--sail-tracking-display);
    color: var(--sail-ink-strong);
  }
  .count { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .right { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; flex-shrink: 1; }
  .endpoint { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); min-width: 0; }
  .gemini-row { display: flex; align-items: center; justify-content: space-between; padding: var(--sail-space-4) var(--sail-space-5); gap: var(--sail-space-3); }
  .gemini-row.divided { border-top: 1px solid var(--sail-divider); }
  .gemini-identity { display: flex; align-items: center; gap: var(--sail-space-3); color: var(--sail-ink-strong); }
  .gemini-name { font-size: var(--sail-text-md); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); }
  .gemini-icon { display: inline-flex; width: 24px; height: 24px; }
  .gemini-icon :global(svg) { width: 100%; height: 100%; }
  .gemini-actions { display: flex; align-items: center; gap: var(--sail-space-2); flex-shrink: 0; }
  .more-spacer { width: var(--sail-control-h-sm); height: var(--sail-control-h-sm); flex-shrink: 0; }
  .loading-row { display: flex; align-items: center; justify-content: center; gap: var(--sail-space-2); padding: var(--sail-space-6); color: var(--sail-ink-muted); font-size: var(--sail-text-xs); }
  .confirm-title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); }
  .confirm-body { font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); }
  .confirm-foot { display: flex; justify-content: flex-end; gap: var(--sail-space-2); }
</style>
