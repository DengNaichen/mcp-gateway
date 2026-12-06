<script lang="ts">
  // Connection & sync configuration aligned with service-detail.html:
  // external section labels, hairline-divided card-groups, subtle field hints,
  // full-width collapsible Advanced bar, and floating sticky dirty save bar.
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { AlertBox, Button, KeyValueRow, Toggle } from '$lib/sail'
  import type { Server } from '$lib/mock/types'
  import { serviceProtocolTag } from '../list/format'
  import { isCLI, isStdio, targetText } from './model'
  import { actions, type View } from './store.svelte'
  import type { Busy } from './busy'
  import Credentials from './Credentials.svelte'
  import Input from './Input.svelte'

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

  function clearedMessage(msg: string): string {
    if (!pendingTargetChange) return msg
    const names = [...v.creds.credentials.filter((e) => e.saved).map((e) => e.name), ...(v.creds.oauth?.authorized ? ['OAuth'] : [])]
    if (names.length === 0) return msg
    for (const n of v.creds.credentials.filter((e) => e.saved)) actions.saveCredentials(v, { [n.name]: '' })
    if (v.creds.oauth?.authorized) actions.clearOAuth(v)
    return t('services.toast.credentials_cleared', msg, names.join(', '))
  }

  function save() {
    if (busy.conn) return
    error = ''
    let next: Server
    try { next = build() } catch (e) { error = (e as Error).message; return }
    const message = clearedMessage(t('services.toast.conn_saved'))
    actions.saveConfig(v, next)
    saved = snapshot()
    toast(message)
  }

  async function copyJSON() {
    await navigator.clipboard.writeText(pretty(s))
    toast(t('services.conn.json_copied'))
  }
</script>

<Credentials {v} {busy} {onprobe} {onswitch} />

<section class="config-section">
  <div class="section-label">{t('services.conn.sync_title')}</div>
  <div class="card-group">
    <div class="cfg-row stack">
      <div class="grid-2" class:single={isCLI(s) || isStdio(s)}>
        <div class="f">
          <span class="cfg-key">{t('services.field.display_name')}</span>
          <Input label={t('services.field.display_name')} bind:value={name} disabled={busy.conn} />
        </div>
        {#if !isCLI(s) && !isStdio(s)}
          <div class="f">
            <span class="cfg-key">Endpoint URL</span>
            <Input label="Endpoint URL" mono bind:value={endpoint} disabled={busy.conn} />
          </div>
        {/if}
      </div>
    </div>

    <div class="cfg-row stack">
      <span class="cfg-key">{t('services.field.description')}</span>
      <Input label={t('services.field.description')} height={58} bind:value={desc} disabled={busy.conn} />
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
          <div class="f"><span class="cfg-key">{t('services.field.command')}</span><Input label={t('services.field.command')} mono bind:value={command} disabled={busy.conn} /></div>
          <div class="f"><span class="cfg-key">{t('services.field.workdir')}</span><Input label={t('services.field.workdir')} mono bind:value={workDir} disabled={busy.conn} /></div>
        </div>
      </div>
      <div class="cfg-row stack">
        <div class="grid-even">
          <div class="f"><span class="cfg-key">{t('services.field.args')}</span><Input label={t('services.field.args')} mono size={12} height={76} bind:value={argsText} disabled={busy.conn} /></div>
          <div class="f"><span class="cfg-key">{t('services.field.env')}</span><Input label={t('services.field.env')} mono size={12} height={76} bind:value={envText} disabled={busy.conn} /></div>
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
    <div class="card-group advanced-body">
      {#if !isCLI(s) && !isStdio(s)}
        <div class="cfg-row stack">
          <div class="copy">
            <span class="cfg-key">{t('services.field.headers')}</span>
            <span class="cfg-hint">{t('services.conn.headers_hint')}</span>
          </div>
          <Input label={t('services.field.headers')} mono size={12} height={76} bind:value={headersText} disabled={busy.conn} />
        </div>
      {/if}
      <div class="cfg-row">
        <span class="cfg-key">{t('services.conn.redact_emails')}</span>
        <Toggle checked={redactEmails} label={t('services.conn.redact_emails')} onchange={(checked) => (redactEmails = checked)} disabled={busy.conn} />
      </div>
      <div class="cfg-row stack">
        <span class="cfg-key">{t('services.conn.redact_fields')}</span>
        <Input label={t('services.conn.redact_fields')} mono placeholder="user.ssn, token" bind:value={redactFields} disabled={busy.conn} />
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
  <div class="save-bar">
    <span class="save-text">{t('services.conn.unsaved')}</span>
    <div class="save-acts">
      <Button size="sm" disabled={busy.conn} onclick={hydrate}>{t('services.conn.discard')}</Button>
      <Button size="sm" variant="primary" disabled={busy.conn} onclick={save}>{t('services.tool.save')}</Button>
    </div>
  </div>
{/if}

<style>
  .config-section { display: flex; flex-direction: column; width: 100%; }
  .section-label { font-size: 12px; font-weight: 600; color: var(--sail-ink-muted); margin-bottom: 8px; }
  .card-group { border: 1px solid var(--sail-surface-border); border-radius: 10px; background: var(--sail-bg-surface); box-shadow: var(--sail-card-shadow); overflow: hidden; }
  .cfg-row { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 13px 16px; }
  .cfg-row + .cfg-row { border-top: 1px solid var(--sail-divider); }
  .cfg-row.stack { flex-direction: column; align-items: stretch; gap: 6px; }
  .cfg-key { font-size: 13px; font-weight: 500; color: var(--sail-ink-strong); }
  .cfg-hint { font-size: 12px; color: var(--sail-ink-muted); }
  .copy { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .f { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .grid-2 { display: grid; grid-template-columns: 220px minmax(0, 1fr); gap: 12px; width: 100%; }
  .grid-2.single { grid-template-columns: 1fr; }
  .grid-even { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; width: 100%; }
  .kv { display: flex; flex-direction: column; width: 100%; gap: 2px; }

  .advanced-toggle { width: 100%; display: flex; align-items: center; justify-content: space-between; padding: 11px 14px; border: 1px solid var(--sail-border); border-radius: 8px; background: var(--sail-bg-subtle); color: var(--sail-ink-muted); font-size: 13px; font-weight: 500; text-align: left; }
  .advanced-toggle:hover { color: var(--sail-ink-strong); background: var(--sail-bg-hover); }
  .caret { flex-shrink: 0; }
  .advanced-body { margin-top: 10px; }

  .save-bar { position: sticky; bottom: 16px; z-index: 2; display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 10px 14px; border-radius: 10px; background: var(--sail-bg-surface); border: 1px solid var(--sail-surface-border); box-shadow: var(--sail-floating-shadow); }
  .save-text { font-size: 13px; font-weight: 500; color: var(--sail-ink-strong); }
  .save-acts { display: flex; align-items: center; gap: 8px; }
</style>
