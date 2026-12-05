<script lang="ts">
  import { route } from '$lib/router.svelte'
  import { t } from '$lib/i18n'
  import type { ScenarioId } from '$lib/mock/scenario.svelte'
  import { Badge, Button, Modal, QuietStatus, SectionHeader, Segmented, Toggle } from '$lib/sail'
  import { protocolTag, isCLI } from './model'
  import { actions, buildView, notify } from './store.svelte'
  import SummaryCard from './SummaryCard.svelte'
  import Banner from './Banner.svelte'
  import ToolsTab from './ToolsTab.svelte'
  import ConnectionTab from './ConnectionTab.svelte'
  import HealthTab from './HealthTab.svelte'
  import Toast from './Toast.svelte'
  import type { Busy } from './busy'

  let { id, sc, sub }: { id: string; sc: ScenarioId; sub: string[] } = $props()

  const v = $derived(buildView(sc, id))
  // svelte-ignore state_referenced_locally
  const initial = ['tools', 'connection', 'health'].indexOf(sub[0] ?? '')
  let subtab = $state(Math.max(0, initial))
  let connMode = $state(0)
  let confirmDeactivate = $state(false)
  let addHttpOpen = $state(false)

  const busy: Busy = $state({ conn: false, toolBatch: false, credential: false, syncing: false, toggle: false, deactivate: false })

  const server = $derived(v?.server)
  const demo = $derived(!!server?.demo)
  const cli = $derived(server ? isCLI(server) : false)
  // Controlled CLI has no health & maintenance tab; demo services only the tools tab.
  const effectiveSubtab = $derived(demo ? 0 : cli && subtab > 1 ? 0 : subtab)
  const tabLabels = $derived(v ? [t('services.tools.whitelist_tab', v.tools.length), t('services.tabs.connection'), ...(cli ? [] : [t('services.tabs.health')])] : [])

  const later = (ms: number, fn: () => void) => setTimeout(fn, ms)

  function probe() {
    if (!v || busy.conn) return
    busy.conn = true
    if (server?.oauth) notify(t('services.toast.oauth_opened', server.name))
    const snapshot = v
    later(server?.oauth ? 1400 : 800, () => {
      const r = actions.probe(snapshot)
      actions.applyProbe(snapshot, r)
      busy.conn = false
      notify(r.ok ? (r.message || t('services.toast.probe_passed')) : t('services.err.probe_failed', r.message))
    })
  }

  function sync() {
    if (!v || busy.syncing) return
    busy.syncing = true
    const n = v.tools.length
    later(900, () => {
      busy.syncing = false
      notify(t('services.toast.synced', n))
    })
  }

  function applyWhitelist(ids: string[], msg: string) {
    if (!v || busy.toolBatch) return
    busy.toolBatch = true
    const snapshot = v
    later(350, () => {
      actions.setWhitelist(snapshot, ids)
      busy.toolBatch = false
      notify(t('services.toast.whitelist_applied', msg, ids.length))
    })
  }

  function toggleEnabled(on: boolean) {
    if (!v) return
    busy.toggle = true
    later(250, () => {
      actions.setServerEnabled(v!, on)
      busy.toggle = false
      notify(t(on ? 'services.toast.server_enabled' : 'services.toast.server_disabled', v!.server.name))
    })
  }

  function deactivate() {
    if (!v) return
    busy.deactivate = true
    const snapshot = v
    later(500, () => {
      actions.deactivate(snapshot)
      busy.deactivate = false
      route.go('/app/services')
      notify(t('services.toast.service_deactivated', snapshot.server.name))
    })
  }

  function bannerAction() {
    if (!v) return
    switch (v.readiness.alertAction) {
      case 'fill_credentials': subtab = 1; connMode = 0; break
      case 'oauth_sign_in':
      case 'test_connection': probe(); break
      case 'open_read_only_tools':
        applyWhitelist(v.tools.filter((x) => x.read_only).map((x) => x.id), t('services.toast.opened_read_only'))
        break
    }
  }

  function switchToOAuth() {
    if (!v || busy.conn || busy.credential) return
    const upg = v.creds.oauth_upgrade
    if (!upg) return
    busy.conn = busy.credential = true
    const snapshot = v
    notify(t('ops.oauth-switch-started', upg.title))
    later(1400, () => {
      actions.switchToOAuth(snapshot)
      busy.conn = busy.credential = false
      notify(t('ops.oauth-switch-ok', upg.title))
    })
  }
</script>

{#if v && server}
  {@const r = v.readiness}
  <div class="top">
    <button class="back" type="button" onclick={() => route.go('/app/services')}>{t('services.detail.back')}</button>
    <Button size="sm" onclick={() => route.go('/app/catalog')}>{t('services.detail.open_in_catalog')}</Button>
  </div>

  <SectionHeader title={server.name}>
    {#snippet right()}
      <span class="tag">{protocolTag(server)}</span>
      {#if demo}
        <span class="demo">{t('common.demo')}</span>
      {:else}
        {#if r.badgeLabel}
          <Badge dot tone={r.badgeTone} label={r.badgeLabel} />
        {:else}
          <QuietStatus label={r.statusLabel} dotColor={r.dotColor} textColor="var(--sail-ink-body)" />
        {/if}
        <div class="sw">
          <span class="tag">{server.enabled ? t('common.enabled') : t('common.disabled')}</span>
          <Toggle checked={server.enabled} label={t('services.detail.enable_label')} disabled={busy.toggle} onchange={toggleEnabled} />
        </div>
        <Button size="sm" disabled={busy.conn || busy.syncing} onclick={probe}>{busy.conn ? t('common.testing') : t('common.test_connection')}</Button>
        {#if server.kind === 'mcp'}
          <Button size="sm" disabled={busy.syncing || busy.conn} onclick={sync}>{busy.syncing ? t('common.syncing') : t('services.detail.sync_tools')}</Button>
        {/if}
        {#if server.kind === 'http'}
          <span class="pri"><Button variant="primary" onclick={() => (addHttpOpen = true)}>{t('services.detail.add_http_tool')}</Button></span>
        {/if}
        <Button variant="danger" disabled={busy.deactivate} onclick={() => (confirmDeactivate = true)}>{t('common.disable')}</Button>
      {/if}
    {/snippet}
  </SectionHeader>

  <Modal bind:open={confirmDeactivate} width={420}>
    <h2 class="dlg-title">{t('services.confirm.deactivate_title', server.name)}</h2>
    <p class="dlg-body">{t('services.confirm.deactivate_body')}</p>
    <div class="dlg-foot">
      <Button onclick={() => (confirmDeactivate = false)}>{t('common.cancel')}</Button>
      <Button variant="primary" onclick={() => { confirmDeactivate = false; deactivate() }}>{t('services.confirm.deactivate_confirm')}</Button>
    </div>
  </Modal>

  <SummaryCard {v} />
  <Banner readiness={r} busy={busy.conn || busy.toolBatch || busy.credential} onaction={bannerAction} onswitch={switchToOAuth} />

  {#if !demo}
    <div class="tabs"><Segmented options={tabLabels} bind:value={subtab} /></div>
  {/if}

  {#if effectiveSubtab === 0}
    <ToolsTab {v} {busy} bind:addHttpOpen onwhitelist={applyWhitelist} onsync={sync} />
  {:else if effectiveSubtab === 1}
    <ConnectionTab {v} {busy} bind:connMode onprobe={probe} onswitch={switchToOAuth} />
  {:else}
    <HealthTab {v} {busy} onprobe={probe} />
  {/if}

  <Toast />
{/if}

<style>
  .top { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .back { padding: 5px 10px; border: 0; border-radius: 6px; background: var(--sail-bg-subtle); font-size: 12.5px; font-weight: 500; color: var(--sail-ink-body); white-space: nowrap; }
  .back:hover { background: var(--sail-bg-hover); }
  .tag { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .demo { font-size: 12px; color: var(--sail-ink-faint); white-space: nowrap; }
  .sw { display: flex; align-items: center; gap: 6px; }
  .pri :global(.btn) { height: auto; padding: 5px 11px; font-size: 12.5px; }
  .tabs { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .dlg-title { margin: 0; font-size: 16px; font-weight: 700; color: var(--sail-ink-strong); }
  .dlg-body { margin: 0; font-size: 12.5px; line-height: 1.5; color: var(--sail-ink-body); }
  .dlg-foot { display: flex; justify-content: flex-end; gap: 8px; }
</style>
