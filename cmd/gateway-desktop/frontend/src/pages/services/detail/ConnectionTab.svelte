<script lang="ts">
  // Connection & sync configuration:
  // external section labels, hairline-divided card-groups, subtle field hints,
  // full-width collapsible Advanced bar, and floating sticky dirty save bar.
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { AlertBox, Button, KeyValueRow, TextArea, TextInput, Toggle } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import type { Server } from '$data/types'
  import { serviceProtocolTag } from '../list/format'
  import { isCLI, isStdio, targetText } from './model'
  import { actions, type View } from './store.svelte'
  import type { Busy } from './busy'
  import Credentials from './Credentials.svelte'

  let {
    v, busy, onprobe, onswitch,
  }: { v: View; busy: Busy; onprobe: () => void; onswitch: () => void } = $props()

  const s = $derived(v.server)
  const pretty = (x: unknown) => JSON.stringify(x, null, 2)

  // HydrateConnForm
  let name = $state('')
  let desc = $state('')
  let endpoint = $state('')
  let command = $state('')
  let workDir = $state('')
  let argsText = $state('[]')
  let envText = $state('{}')
  let headersText = $state('{}')
  let oauth = $state(false)
  let redactEmails = $state(false)
  let redactFields = $state('')
  let autoSync = $state(false)
  let advanced = $state(false)
  let saved = $state('')
  let error = $state('')

  function hydrate() {
    const x = s
    name = x.name; desc = x.description; endpoint = x.endpoint; command = x.command ?? ''; workDir = x.work_dir ?? ''
    argsText = x.args?.length ? pretty(x.args) : '[]'
    envText = x.env && Object.keys(x.env).length ? pretty(x.env) : '{}'
    headersText = x.headers && Object.keys(x.headers).length ? pretty(x.headers) : '{}'
    oauth = !!x.oauth; redactEmails = !!x.redact_emails; redactFields = (x.redact_fields ?? []).join(', ')
    autoSync = !!x.auto_sync
    saved = snapshot()
    error = ''
  }
  hydrate()

  function snapshot() {
    return JSON.stringify([name, desc, endpoint, command, workDir, argsText, envText, headersText, oauth, autoSync, redactEmails, redactFields])
  }

  const dirty = $derived(snapshot() !== saved)

  class FormError extends Error {}
  const parseJSON = <T,>(raw: string, key: string): T => {
    const trimmed = raw.trim()
    if (!trimmed) return (key === 'services.err.args_format' ? [] : {}) as T
    try { return JSON.parse(trimmed) as T } catch (e) { throw new FormError(`${t(key)}: ${(e as Error).message}`) }
  }

  /** BuildServerFromConnForm */
  function build(): Server {
    const out: Server = { ...s, name: name.trim(), description: desc.trim(), redact_emails: redactEmails,
      redact_fields: redactFields.split(',').map((x) => x.trim()).filter(Boolean) }
    if (out.kind === 'mcp') out.auto_sync = autoSync
    if (isCLI(out)) return out
    if (isStdio(out)) {
      out.command = command.trim(); out.work_dir = workDir.trim()
      out.args = parseJSON<string[]>(argsText, 'services.err.args_format')
      out.env = parseJSON<Record<string, string>>(envText, 'services.err.env_format')
      out.oauth = false; out.endpoint = ''; out.headers = null
      return out
    }
    out.oauth = out.kind === 'http' ? false : oauth
    out.endpoint = endpoint.trim()
    out.headers = parseJSON<Record<string, string>>(headersText, 'services.err.headers_format')
    out.args = null; out.env = null
    return out
  }

  /** UpstreamTargetChanged, comparing only the fields that define the target. */
  function targetChanged(a: Server, b: Server): boolean {
    if (isCLI(a)) return a.command !== b.command
    if (isStdio(a)) return a.command !== b.command || (a.work_dir ?? '') !== (b.work_dir ?? '') || (a.args ?? []).join('\0') !== (b.args ?? []).join('\0')
    return a.endpoint !== b.endpoint
  }

  const pendingTargetChange = $derived.by(() => {
    try {
      return targetChanged(s, build())
    } catch { return false }
  })

  async function save() {
    if(busy.conn)return
    busy.conn=true
    error=''
    try{
      const result=await actions.saveConfig(v,build())
      const cleared=[...(result.cleared_credentials??[])]
      if('oauth_cleared' in result && result.oauth_cleared)cleared.push('OAuth')
      saved=snapshot()
      const msg=t('services.toast.conn_saved')
      toast(cleared.length?t('services.toast.credentials_cleared',msg,cleared.join(', ')):msg)
    }catch(cause){error=String(cause)}
    finally{busy.conn=false}
  }
  async function copyJSON() {
    await copyWithToast(pretty(s), t('services.conn.json_copied'))
  }
</script>

<Credentials {v} {busy} {onprobe} {onswitch} />

<section class="config-section">
  <div class="section-head">
    <div class="section-label">{t('services.conn.sync_title')}</div>
    <Button size="sm" loading={busy.conn} disabled={busy.syncing || busy.credential || !s.enabled} onclick={onprobe}>{t('common.test_connection')}</Button>
  </div>
  <div class="card-group sail-elev-card">
    <div class="cfg-row stack">
      <div class="grid-2" class:single={isCLI(s) || isStdio(s)}>
        <div class="f">
          <span class="cfg-key">{t('services.field.display_name')}</span>
          <TextInput ariaLabel={t('services.field.display_name')} bind:value={name} disabled={busy.conn} />
        </div>
        {#if !isCLI(s) && !isStdio(s)}
          <div class="f">
            <span class="cfg-key">Endpoint URL</span>
            <TextInput ariaLabel="Endpoint URL" mono bind:value={endpoint} disabled={busy.conn} />
          </div>
        {/if}
      </div>
    </div>

    <div class="cfg-row stack">
      <span class="cfg-key">{t('services.field.description')}</span>
      <TextArea ariaLabel={t('services.field.description')} minHeight={58} rows={2} bind:value={desc} disabled={busy.conn} />
    </div>

    {#if isCLI(s)}
      <div class="cfg-row stack">
        <div class="kv">
          <KeyValueRow key={t('services.cli.command_label')} value={targetText(s)} mono />
          <KeyValueRow key="SHA-256" value={(s.command_sha256 ?? '').toLowerCase()} mono />
          <KeyValueRow key={t('services.field.env')} value={'GH_TOKEN = ${GH_TOKEN}'} mono />
        </div>
      </div>
    {:else if isStdio(s)}
      <div class="cfg-row stack">
        <div class="grid-even">
          <div class="f"><span class="cfg-key">{t('services.field.command')}</span><TextInput ariaLabel={t('services.field.command')} mono bind:value={command} disabled={busy.conn} /></div>
          <div class="f"><span class="cfg-key">{t('services.field.workdir')}</span><TextInput ariaLabel={t('services.field.workdir')} mono bind:value={workDir} disabled={busy.conn} /></div>
        </div>
      </div>
      <div class="cfg-row stack">
        <div class="grid-even">
          <div class="f"><span class="cfg-key">{t('services.field.args')}</span><TextArea ariaLabel={t('services.field.args')} mono minHeight={76} bind:value={argsText} disabled={busy.conn} /></div>
          <div class="f"><span class="cfg-key">{t('services.field.env')}</span><TextArea ariaLabel={t('services.field.env')} mono minHeight={76} bind:value={envText} disabled={busy.conn} /></div>
        </div>
      </div>
    {:else if s.kind === 'mcp'}
      <div class="cfg-row">
        <span class="cfg-key">{t('services.conn.oauth_checkbox')}</span>
        <Toggle checked={oauth} label={t('services.conn.oauth_checkbox')} onchange={(checked) => (oauth = checked)} disabled={busy.conn} />
      </div>
    {/if}

    {#if s.kind === 'mcp'}
      <div class="cfg-row">
        <div class="copy">
          <span class="cfg-key">{t('services.conn.auto_sync')}</span>
          <span class="cfg-hint">{t('services.conn.auto_sync_hint')}</span>
        </div>
        <Toggle checked={autoSync} label={t('services.conn.auto_sync')} onchange={(checked) => (autoSync = checked)} disabled={busy.conn} />
      </div>
    {/if}
  </div>
</section>

<section class="config-section">
  <button type="button" class="advanced-toggle" aria-expanded={advanced} onclick={() => (advanced = !advanced)}>
    <span>{t('services.conn.advanced_summary')}</span>
    <span class="caret" aria-hidden="true">{advanced ? '▾' : '▸'}</span>
  </button>

  {#if advanced}
    <div class="card-group sail-elev-card advanced-body">
      {#if !isCLI(s) && !isStdio(s)}
        <div class="cfg-row stack">
          <div class="copy">
            <span class="cfg-key">{t('services.field.headers')}</span>
            <span class="cfg-hint">{t('services.conn.headers_hint')}</span>
          </div>
          <TextArea ariaLabel={t('services.field.headers')} mono minHeight={76} bind:value={headersText} disabled={busy.conn} />
        </div>
      {/if}
      <div class="cfg-row">
        <span class="cfg-key">{t('services.conn.redact_emails')}</span>
        <Toggle checked={redactEmails} label={t('services.conn.redact_emails')} onchange={(checked) => (redactEmails = checked)} disabled={busy.conn} />
      </div>
      <div class="cfg-row stack">
        <span class="cfg-key">{t('services.conn.redact_fields')}</span>
        <TextInput ariaLabel={t('services.conn.redact_fields')} mono placeholder="user.ssn, token" bind:value={redactFields} disabled={busy.conn} />
      </div>
      <div class="cfg-row">
        <div class="copy">
          <span class="cfg-key">{t('services.conn.raw_json')}</span>
          <span class="cfg-hint mono">{t('services.conn.raw_json_meta', s.id, serviceProtocolTag(s))}</span>
        </div>
        <Button size="sm" onclick={copyJSON}>{t('services.conn.copy_json')}</Button>
      </div>
    </div>
  {/if}
</section>

{#if error}<AlertBox tone="danger" title={t('services.conn.error_title')} detail={error} />{/if}
{#if pendingTargetChange}
  <AlertBox tone="warning" title={t('services.conn.target_change_title')} detail={t('services.conn.target_change_body')} />
{/if}

{#if dirty}
  <div class="save-bar sail-popover-surface">
    <span class="save-text">{t('services.conn.unsaved')}</span>
    <div class="save-acts">
      <Button size="sm" disabled={busy.conn} onclick={hydrate}>{t('services.conn.discard')}</Button>
      <Button size="sm" variant="primary" disabled={busy.conn} onclick={save}>{t('services.tool.save')}</Button>
    </div>
  </div>
{/if}

<style>
  .config-section { display: flex; flex-direction: column; width: 100%; }
  .section-head { display: flex; align-items: center; justify-content: space-between; gap: var(--sail-space-3); margin-bottom: var(--sail-space-2); }
  .section-head .section-label { margin-bottom: 0; }
  .section-label { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); margin-bottom: var(--sail-space-2); }
  .card-group { border-radius: var(--sail-radius-lg); background: var(--sail-bg-surface); overflow: hidden; }
  .cfg-row { display: flex; align-items: center; justify-content: space-between; gap: var(--sail-space-4); padding: var(--sail-space-3) var(--sail-space-4); }
  .cfg-row + .cfg-row { border-top: 1px solid var(--sail-divider); }
  .cfg-row.stack { flex-direction: column; align-items: stretch; gap: var(--sail-space-1_5); }
  .cfg-key { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .cfg-hint { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .copy { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .f { display: flex; flex-direction: column; gap: var(--sail-space-1_5); min-width: 0; }
  .grid-2 { display: grid; grid-template-columns: 220px minmax(0, 1fr); gap: var(--sail-space-3); width: 100%; }
  .grid-2.single { grid-template-columns: 1fr; }
  .grid-even { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--sail-space-3); width: 100%; }
  .kv { display: flex; flex-direction: column; width: 100%; gap: 2px; }

  .advanced-toggle {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: var(--sail-space-3) var(--sail-space-4);
    border: 1px solid var(--sail-border);
    border-radius: var(--sail-radius-md);
    background: var(--sail-bg-subtle);
    color: var(--sail-ink-muted);
    font-size: var(--sail-text-sm);
    font-weight: var(--sail-weight-medium);
    text-align: left;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .advanced-toggle:hover { color: var(--sail-ink-strong); background: var(--sail-bg-hover); }
  .advanced-toggle:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .caret { flex-shrink: 0; }
  .advanced-body { margin-top: var(--sail-space-3); }

  .save-bar { position: sticky; bottom: var(--sail-space-4); z-index: var(--sail-z-sticky); display: flex; align-items: center; justify-content: space-between; gap: var(--sail-space-3); padding: var(--sail-space-3) var(--sail-space-4); }
  .save-text { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .save-acts { display: flex; align-items: center; gap: var(--sail-space-2); }
</style>
