<script lang="ts">
  // Connected clients (cmd/gateway-desktop/internal/clients/clients.go RenderClients).
  // Actions mirror Core.RunClientAction: busy while "running", status rows
  // reloaded afterwards, the error box is set on failure and a toast on success.
  import { untrack } from 'svelte'
  import { clientSession } from './state.svelte'
  import { t } from '$lib/i18n'
  import { clientIcon } from '$lib/clientIcons'
  import { scenario } from '$lib/mock/scenario.svelte'
  import {
    applyConfigAction, applyPluginAction, clientAgents, clientVerificationPrompt,
    type ClientsSnapshot, type ConfigAction, type PluginAction,
  } from '$lib/mock/clients'
  import { AlertBox, Button, FlushCard } from '$lib/sail'
  import type { PageProps } from '../index'
  import CliCard from './CliCard.svelte'
  import GeminiGuide from './GeminiGuide.svelte'
  import HookModal from '$lib/HookModal.svelte'
  import LegacyRow from './LegacyRow.svelte'
  import PluginRow from './PluginRow.svelte'
  import VerifyModal from './VerifyModal.svelte'
  import { toast } from '$lib/toast.svelte'

  let { path: _path }: PageProps = $props()

  const st = $derived.by(() => {
    const sc = scenario()
    return untrack(() => clientSession(sc))
  })
  const snap = $derived(st.snapshot)
  let verifyOpen = $state(false)
  let verifyId = $state('')
  let hookOpen = $state(false)
  let hookIdx = $state(1)
  let geminiOpen = $state(false)
  const geminiIcon = clientIcon('gemini')
  const gatewayName = $derived(snap.slug === 'mcp-gateway-dev' ? 'MCP Gateway Dev' : 'MCP Gateway')

  const installedCount = $derived(snap.plugins.filter((p) => p.state === 'client.state.installed').length)
  const legacyMap = $derived(new Map(snap.configs.map((c) => [c.id, c])))
  const verifyName = $derived(clientAgents.find((a) => a.id === verifyId)?.name ?? verifyId)

  type Kind = 'plugin' | 'config' | 'refresh'
  /** RunClientAction: op returns an error message ('' = ok). */
  function run(kind: Kind, op: ((next: ClientsSnapshot) => string) | null, successToast = '') {
    const current = st
    if (current.busy) return
    current.busy = true
    setTimeout(() => {
      const next = $state.snapshot(current.snapshot) as ClientsSnapshot
      const err = op ? op(next) : ''
      current.snapshot = next
      current.busy = false
      if (kind === 'refresh') {
        current.pluginError = ''
        current.configError = ''
      } else if (kind === 'plugin') current.pluginError = err
      else current.configError = err
      if (!err && successToast) toast(successToast)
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
    toast(t('ops.copied-verify-prompt-for', name))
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
      <Button size="sm" disabled={st.busy} onclick={checkUpdates}>{t('ops.check-plugin-updates')}</Button>
    {:else}
      <Button size="sm" disabled={st.busy} onclick={() => run('refresh', null)}>{t('ops.refresh-status')}</Button>
    {/if}
  </div>
</div>

{#if st.pluginError}<AlertBox tone="danger" title={t('ops.plugin-action-failed')} detail={st.pluginError} />{/if}
{#if st.configError}<AlertBox tone="danger" title={t('ops.config-action-failed')} detail={st.configError} />{/if}

<FlushCard>
  {#if snap.pluginsAvailable}
    {#each snap.plugins as row, i (row.id)}
      <PluginRow
        {row}
        legacy={legacyMap.get(row.id)}
        busy={st.busy}
        divider={i > 0}
        onplugin={(a) => runPlugin(row.id, a)}
        onconfig={(a) => runConfig(row.id, a)}
        onverify={() => openVerify(row.id)}
        oncopyprompt={() => copyPrompt(row.id, row.name)}
        onhook={() => openHook(row.id)}
        oninspect={() => (st.pluginError = t('ops.client-error-detail', row.name, row.detail ?? ''))}
      />
    {/each}
  {:else}
    {#each snap.configs as row, i (row.id)}
      <LegacyRow
        {row}
        busy={st.busy}
        divider={i > 0}
        onconfig={(a) => runConfig(row.id, a)}
        onhook={() => openHook(row.id)}
        oninspect={() => (st.configError = t('ops.client-error-detail', row.name, row.detail))}
      />
    {/each}
  {/if}
  <div class="gemini-row" class:divided={(snap.pluginsAvailable ? snap.plugins.length : snap.configs.length) > 0}>
    <div class="gemini-identity">
      {#if geminiIcon}<span class="gemini-icon" aria-hidden="true">{@html geminiIcon}</span>{/if}
      <strong>Gemini for Mac</strong>
    </div>
    <div class="gemini-actions">
      <Button size="sm" onclick={() => (geminiOpen = true)}>{t('ops.gemini-setup')}</Button>
      {#if snap.pluginsAvailable}<span class="more-spacer" aria-hidden="true"></span>{/if}
    </div>
  </div>
</FlushCard>

<CliCard cli={snap.cli} />

<VerifyModal bind:open={verifyOpen} clientName={verifyName} prompt={clientVerificationPrompt(snap, verifyId)} />
<HookModal bind:open={hookOpen} bind:agentIdx={hookIdx} />
<GeminiGuide bind:open={geminiOpen} endpoint={snap.endpoint} name={gatewayName} />

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 16px; }
  .left { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 3px; }
  .titles { display: flex; align-items: baseline; gap: 12px; }
  h1 { margin: 0; font-size: 21px; font-weight: 700; letter-spacing: -0.2px; color: var(--sail-ink-strong); }
  .count { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .right { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .endpoint { font-size: 12px; color: var(--sail-ink-muted); }
  .gemini-row { display: flex; align-items: center; justify-content: space-between; padding: 14px 18px; gap: 12px; }
  .gemini-row.divided { border-top: 1px solid var(--sail-divider); }
  .gemini-identity { display: flex; align-items: center; gap: 10px; font-size: 14px; color: var(--sail-ink-strong); }
  .gemini-icon { display: inline-flex; width: 26px; height: 26px; }
  .gemini-icon :global(svg) { width: 100%; height: 100%; }
  .gemini-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
  .more-spacer { width: 28px; height: 28px; flex-shrink: 0; }
</style>
