<script lang="ts">
  // Connected clients (cmd/gateway-desktop/internal/clients/clients.go RenderClients).
  // Actions mirror Core.RunClientAction: busy while "running", status rows
  // reloaded afterwards, the error box is set on failure and a toast on success.
  import { untrack } from 'svelte'
  import { t } from '$lib/i18n'
  import { scenario } from '$lib/mock/scenario.svelte'
  import {
    applyConfigAction, applyPluginAction, clientAgents, clientsSnapshot, clientVerificationPrompt,
    type ClientsSnapshot, type ConfigAction, type PluginAction,
  } from '$lib/mock/clients'
  import { AlertBox, Button, FlushCard } from '$lib/sail'
  import type { PageProps } from '../index'
  import CliCard from './CliCard.svelte'
  import HookModal from './HookModal.svelte'
  import LegacyRow from './LegacyRow.svelte'
  import PluginRow from './PluginRow.svelte'
  import Toasts from './Toasts.svelte'
  import VerifyModal from './VerifyModal.svelte'
  import { notify } from './toast.svelte'

  let { path: _path }: PageProps = $props()

  const base = $derived(clientsSnapshot(scenario()))
  let work = $state<ClientsSnapshot | null>(null)
  const snap = $derived(work ?? base)

  let busy = $state(false)
  let pluginError = $state('')
  let configError = $state('')
  let verifyOpen = $state(false)
  let verifyId = $state('')
  let hookOpen = $state(false)
  let hookIdx = $state(1)

  // A scenario switch is a new machine: drop local edits.
  $effect.pre(() => {
    scenario()
    untrack(() => {
      work = null
      busy = false
      pluginError = ''
      configError = ''
    })
  })

  const installedCount = $derived(snap.plugins.filter((p) => p.state === 'client.state.installed').length)
  const legacyMap = $derived(new Map(snap.configs.map((c) => [c.id, c])))
  const verifyName = $derived(clientAgents.find((a) => a.id === verifyId)?.name ?? verifyId)

  type Kind = 'plugin' | 'config' | 'refresh'
  /** RunClientAction: op returns an error message ('' = ok). */
  function run(kind: Kind, op: ((next: ClientsSnapshot) => string) | null, successToast = '') {
    if (busy) return
    busy = true
    setTimeout(() => {
      const next = $state.snapshot(snap) as ClientsSnapshot
      const err = op ? op(next) : ''
      work = next
      busy = false
      if (kind === 'refresh') {
        pluginError = ''
        configError = ''
      } else if (kind === 'plugin') pluginError = err
      else configError = err
      if (!err && successToast) notify(successToast)
    }, 650)
  }

  const pluginToast: Record<PluginAction, string> = {
    install: 'ops.plugin-installed', update: 'ops.plugin-updated', remove: 'ops.plugin-removed',
  }
  const configToast: Record<ConfigAction, string> = {
    write: 'ops.config-written', update: 'ops.config-updated', revoke: 'ops.config-revoked',
  }
  const runPlugin = (id: string, action: PluginAction) =>
    run('plugin', (n) => applyPluginAction(n, id, action), t(pluginToast[action]))
  const runConfig = (id: string, action: ConfigAction) =>
    run('config', (n) => applyConfigAction(n, id, action), t(configToast[action]))

  function checkUpdates() {
    run('plugin', (n) => {
      const err = n.failures.check
      if (err && n.lastCheckSuccess) return t('ops.plugin-check-failed-last-success', err, n.lastCheckSuccess)
      return err ?? ''
    })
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
    void navigator.clipboard?.writeText(clientVerificationPrompt(snap, id))
    notify(t('ops.copied-verify-prompt-for', name))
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
      <Button size="sm" disabled={busy} onclick={checkUpdates}>{t('ops.check-plugin-updates')}</Button>
    {:else}
      <Button size="sm" disabled={busy} onclick={() => run('refresh', null)}>{t('ops.refresh-status')}</Button>
    {/if}
  </div>
</div>

{#if pluginError}<AlertBox tone="danger" title={t('ops.plugin-action-failed')} detail={pluginError} />{/if}
{#if configError}<AlertBox tone="danger" title={t('ops.config-action-failed')} detail={configError} />{/if}

<FlushCard>
  {#if snap.pluginsAvailable}
    {#each snap.plugins as row, i (row.id)}
      <PluginRow
        {row}
        legacy={legacyMap.get(row.id)}
        {busy}
        divider={i > 0}
        onplugin={(a) => runPlugin(row.id, a)}
        onconfig={(a) => runConfig(row.id, a)}
        onverify={() => openVerify(row.id)}
        oncopyprompt={() => copyPrompt(row.id, row.name)}
        onhook={() => openHook(row.id)}
        oninspect={() => (pluginError = t('ops.client-error-detail', row.name, row.detail ?? ''))}
      />
    {/each}
  {:else}
    {#each snap.configs as row, i (row.id)}
      <LegacyRow
        {row}
        {busy}
        divider={i > 0}
        onconfig={(a) => runConfig(row.id, a)}
        onhook={() => openHook(row.id)}
        oninspect={() => (configError = t('ops.client-error-detail', row.name, row.detail))}
      />
    {/each}
  {/if}
</FlushCard>

<CliCard cli={snap.cli} />

<VerifyModal bind:open={verifyOpen} clientName={verifyName} prompt={clientVerificationPrompt(snap, verifyId)} />
<HookModal bind:open={hookOpen} bind:agentIdx={hookIdx} />
<Toasts />

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 16px; }
  .left { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 3px; }
  .titles { display: flex; align-items: baseline; gap: 12px; }
  h1 { margin: 0; font-size: 21px; font-weight: 700; letter-spacing: -0.2px; color: var(--sail-ink-strong); }
  .count { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .right { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .endpoint { font-size: 12px; color: var(--sail-ink-muted); }
</style>
