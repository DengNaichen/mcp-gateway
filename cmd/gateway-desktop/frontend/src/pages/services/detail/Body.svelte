<script lang="ts">
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { Badge, Button, Modal, QuietStatus, Toggle } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import type { ScenarioId } from '$data/scenario.svelte'
  import { actions, buildView } from './store.svelte'
  import { ls } from '../list/model.svelte'
  import { isHealthyReady } from '../readiness'
  import { Banner } from '@mcp-gateway/ui/views/services'
  import ToolsTab from './ToolsTab.svelte'
  import ConnectionTab from './ConnectionTab.svelte'
  import ToolEditModal from './ToolEditModal.svelte'
  import AddHttpToolModal from './AddHttpToolModal.svelte'
  import type { Busy } from './busy'

  let { id, sc, sub }: { id: string; sc: ScenarioId; sub: string[] } = $props()
  const basePath = $derived(`/app/services/${id}`)
  const v = $derived(buildView(sc, id))
  const server = $derived(v?.server)
  const tools = $derived(v?.tools ?? [])
  const config = $derived(!server?.demo && (sub[0] === 'config' || sub[0] === 'connection'))
  const selected = $derived(sub[0] === 'tools' && tools.find((tool) => encodeURIComponent(tool.id) === sub[1]))
  const banner = $derived.by(() => {
    const readiness = v?.readiness
    if (!readiness) return null
    const key = readiness.alertAction === 'oauth_sign_in' ? 'services.detail.reauthorize'
      : readiness.alertAction === 'test_connection' && readiness.alertTone === 'danger' ? 'services.detail.retry' : ''
    return key ? { ...readiness, alertActionLabel: t(key) } : readiness
  })
  const enabled = $derived(tools.filter((tool) => tool.enabled))
  const writes = $derived(enabled.filter((tool) => !tool.read_only).length)
  let confirmDelete = $state(false)
  let deleting = $state(false)
  let addHttpOpen = $state(false)
  let menu = $state<HTMLDetailsElement>()
  const busy: Busy = $state({ conn: false, credential: false, syncing: false })

  async function probe() {
    if (!v || busy.conn) return
    busy.conn=true
    try {
      const result=await actions.probe(v)
      toast(result.ok ? result.message : t('services.err.probe_failed',result.message))
    } catch(error){toast(String(error),'danger')}
    finally{busy.conn=false}
  }
  async function sync() {
    if(!v || busy.syncing)return
    busy.syncing=true
    try{toast(t('services.toast.synced',await actions.sync(v)))}catch(error){toast(String(error),'danger')}
    finally{busy.syncing=false}
  }
  async function bannerAction(){
    if(!v)return
    switch(v.readiness.alertAction){
      case 'fill_credentials': route.go(basePath+'/config'); break
      case 'oauth_sign_in': case 'test_connection': await probe();break
      case 'open_read_only_tools':
        try { await actions.setWhitelist(v,v.tools.filter(t=>t.read_only).map(t=>t.id));toast(t('services.toast.opened_read_only')) }
        catch(error){toast(String(error),'danger')}
    }
  }
  async function switchToOAuth(){
    if(!v || busy.conn || busy.credential || !v.creds.oauth_upgrade)return
    const upgrade=v.creds.oauth_upgrade
    busy.conn=busy.credential=true
    try{await actions.switchToOAuth(v);toast(t('ops.oauth-switch-ok',upgrade.title))}
    catch(error){toast(String(error),'danger')}
    finally{busy.conn=busy.credential=false}
  }
  async function remove() {
    if (!v || deleting) return
    deleting = true
    const name = v.server.name
    try {
      await actions.deleteService(v)
      confirmDelete = false
      ls.subtab = 0
      route.go('/app/services')
      toast(t('services.detail.deleted', name))
    } catch (error) {
      toast(String(error), 'danger')
    } finally {
      deleting = false
    }
  }
  async function setEnabled(enabled:boolean){
    if(v)try{await actions.setServerEnabled(v,enabled)}catch(error){toast(String(error),'danger')}
  }
  function choose(action: () => void) {
    if (menu) menu.open = false
    action()
  }

  async function copy(value: string, key: string) {
    await copyWithToast(value, t(key))
  }
</script>

<svelte:window onclick={(event) => { if (menu && !menu.contains(event.target as Node)) menu.open = false }} />

{#if v && server}
  {@const r = v.readiness}
  <div class="header">
    <div class="identity">
      <h1 class="ellipsis" title={server.name}>{server.name}</h1>
      <div class="meta">
        <QuietStatus label={r.statusLabel || r.badgeLabel} dotColor={r.dotColor} textColor="var(--sail-ink-muted)" />
        {#if r.credSummary}<span>·</span><span>{r.credSummary}</span>{/if}
        <span>·</span><span class="tnum">{t('services.detail.open_count', enabled.length, tools.length)}</span>
        {#if writes}<Badge tone="warning" label={t('common.write_badge', writes)} />
        {:else}<span>·</span><span>{t('services.tools.filter_read_only')}</span>{/if}
      </div>
    </div>
    {#if server.demo}
      <span class="meta">{t('common.demo')}</span>
    {:else}
      <div class="actions">
        <span class="meta">{t(server.enabled ? 'common.enabled' : 'common.disabled')}</span>
        <Toggle checked={server.enabled} label={t('services.detail.enable_label')} disabled={busy.conn}
          onchange={setEnabled} />
        {#if server.enabled && !isHealthyReady(r)}
          <Button size="sm" loading={busy.conn} disabled={busy.syncing} onclick={probe}>{t('common.test_connection')}</Button>
        {/if}
        {#if server.kind === 'mcp'}
          <Button size="sm" disabled={busy.syncing || busy.conn} onclick={sync}>{t(busy.syncing ? 'common.syncing' : 'services.detail.sync_tools')}</Button>
        {:else if server.kind === 'http'}
          <Button size="sm" onclick={() => (addHttpOpen = true)}>{t('services.detail.add_http_tool')}</Button>
        {/if}
        <details bind:this={menu}>
          <summary class="sail-elev-control" aria-label={t('ops.more-actions-for', server.name)}>⋯</summary>
          <div class="menu sail-popover-surface">
            <button type="button" disabled={busy.conn || busy.syncing} onclick={() => choose(probe)}>{t('common.test_connection')}</button>
            <button type="button" disabled={!server.endpoint} onclick={() => choose(() => copy(server?.endpoint ?? '', 'services.toast.endpoint_copied'))}>{t('services.detail.copy_endpoint')}</button>
            <button type="button" onclick={() => choose(() => copy(id, 'services.detail.id_copied'))}>{t('services.detail.copy_id')}</button>
            <div class="menu-sep" role="separator"></div>
            <button type="button" class="danger" disabled={busy.conn || busy.syncing} onclick={() => choose(() => (confirmDelete = true))}>{t('services.detail.delete')}</button>
          </div>
        </details>
      </div>
    {/if}
  </div>

  <Modal bind:open={confirmDelete} width={420}>
    <h2>{t('services.detail.delete_title', server.name)}</h2>
    <p>{t('services.detail.delete_body')}</p>
    <div class="actions footer">
      <Button disabled={deleting} onclick={() => (confirmDelete = false)}>{t('common.cancel')}</Button>
      <Button variant="danger" disabled={deleting} onclick={remove}>{t('services.detail.delete')}</Button>
    </div>
  </Modal>

  {#if !server.demo}
    {#if banner}<Banner title={banner.alertTitle} detail={banner.alertDetail} tone={banner.alertTone}>
      {#snippet actions()}
        {#if banner.oauthUpgrade}
          <Button variant="primary" size="sm" disabled={busy.conn || busy.credential} onclick={switchToOAuth}>{t('readiness.action.switch_oauth')}</Button>
        {/if}
        {#if banner.alertAction !== 'none' && banner.alertActionLabel}
          <Button variant={banner.alertTone === 'danger' && !banner.oauthUpgrade ? 'primary' : 'secondary'} size="sm"
            disabled={busy.conn || busy.credential} onclick={bannerAction}>{banner.alertActionLabel}</Button>
        {/if}
      {/snippet}
    </Banner>{/if}
    <div class="tabs" role="tablist">
      <button type="button" role="tab" aria-selected={!config} onclick={() => route.go(basePath)}>{t('services.tabs.tools')} {#if tools.length}<small class="tnum">{tools.length}</small>{/if}</button>
      <button type="button" role="tab" aria-selected={config} onclick={() => route.go(`${basePath}/config`)}>{t('services.tabs.config')}</button>
    </div>
  {/if}

  {#if !server.demo && config}
    <ConnectionTab {v} {busy} onprobe={probe} onswitch={switchToOAuth} />
  {:else}
    <ToolsTab {v} selectedId={selected ? selected.id : ''} onadd={() => (addHttpOpen = true)} onsync={sync} />
  {/if}
  {#if selected}
    {#key selected.id}
      <ToolEditModal {v} tool={selected} onclose={() => route.go(basePath)} />
    {/key}
  {/if}
  {#if addHttpOpen}
    <AddHttpToolModal {v} bind:open={addHttpOpen} />
  {/if}
{/if}

<style>
  .header { display: flex; align-items: center; gap: var(--sail-space-3); }
  .identity { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: var(--sail-space-1); }
  h1 {
    margin: 0;
    font-family: var(--sail-font-display);
    font-size: var(--sail-text-xl);
    font-weight: var(--sail-weight-semibold);
    line-height: var(--sail-leading-tight);
    letter-spacing: var(--sail-tracking-display);
    color: var(--sail-ink-strong);
  }
  .meta { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sail-space-2); font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .actions { display: flex; align-items: center; justify-content: flex-end; flex-wrap: wrap; gap: var(--sail-space-2); }
  details { position: relative; }
  summary {
    display: grid;
    place-items: center;
    width: var(--sail-control-h-sm);
    height: var(--sail-control-h-sm);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    color: var(--sail-ink-body);
    cursor: pointer;
    list-style: none;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  summary:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  summary:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  summary::-webkit-details-marker { display: none; }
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
  .menu button:hover:not(:disabled) { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .menu button:focus-visible { outline: none; background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .menu button:disabled { opacity: 0.45; cursor: default; }
  .menu .danger { color: var(--sail-danger-ink); }
  .menu .danger:hover:not(:disabled) { background: var(--sail-danger-bg); transition-duration: 0ms; }
  .menu-sep { height: 1px; background: var(--sail-divider); margin: var(--sail-space-1) 0; }
  .tabs { display: flex; gap: var(--sail-space-1); border-bottom: 1px solid var(--sail-divider); }
  .tabs button {
    padding: var(--sail-space-2) var(--sail-space-3);
    margin-bottom: -1px;
    border: 0;
    border-bottom: 2px solid transparent;
    background: none;
    color: var(--sail-ink-muted);
    font-size: var(--sail-text-sm);
    font-weight: var(--sail-weight-medium);
    transition: color var(--sail-duration-fast) var(--sail-ease), border-color var(--sail-duration-fast) var(--sail-ease);
  }
  .tabs button:hover { color: var(--sail-ink-strong); }
  .tabs button:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); border-radius: var(--sail-radius-xs); }
  .tabs button[aria-selected="true"] { color: var(--sail-ink-strong); border-bottom-color: var(--sail-accent); }
  small { margin-left: var(--sail-space-1); color: var(--sail-ink-faint); font-size: var(--sail-text-xs); }
  .tabs button[aria-selected="true"] small { color: var(--sail-ink-muted); }
  h2, p { margin: 0; }
  h2 { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); }
  p { font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); }
</style>
