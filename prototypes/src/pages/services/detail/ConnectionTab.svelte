<script lang="ts">
  // renderServiceConnectionTab (services/connection.go).
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { AlertBox, Button, Card, CardTitle, KeyValueRow, Toggle } from '$lib/sail'
  import type { Server } from '$lib/mock/types'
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

<Card>
  <CardTitle title={t('services.conn.sync_title')} />
  <div class="two">
    <div class="f g"><span class="fl">{t('services.field.display_name')}</span><Input label={t('services.field.display_name')} bind:value={name} disabled={busy.conn} /></div>
    {#if !isCLI(s) && !isStdio(s)}
      <div class="f g"><span class="fl">Endpoint URL</span><Input label="Endpoint URL" mono bind:value={endpoint} disabled={busy.conn} /></div>
    {/if}
  </div>
  <div class="f"><span class="fl">{t('services.field.description')}</span><Input label={t('services.field.description')} height={54} bind:value={desc} disabled={busy.conn} /></div>

  {#if isCLI(s)}
    <div class="kv">
      <KeyValueRow key={t('services.cli.command_label')} value={targetText(s)} mono />
      <KeyValueRow key="SHA-256" value={(s.command_sha256 ?? '').toLowerCase()} mono />
      <KeyValueRow key={t('services.field.env')} value={'GH_TOKEN = ${GH_TOKEN}'} mono />
    </div>
  {:else if isStdio(s)}
    <div class="two">
      <div class="f g"><span class="fl">{t('services.field.command')}</span><Input label={t('services.field.command')} mono bind:value={command} disabled={busy.conn} /></div>
      <div class="f g"><span class="fl">{t('services.field.workdir')}</span><Input label={t('services.field.workdir')} mono bind:value={workDir} disabled={busy.conn} /></div>
    </div>
    <div class="two">
      <div class="f g"><span class="fl">{t('services.field.args')}</span><Input label={t('services.field.args')} mono size={12} height={76} bind:value={argsText} disabled={busy.conn} /></div>
      <div class="f g"><span class="fl">{t('services.field.env')}</span><Input label={t('services.field.env')} mono size={12} height={76} bind:value={envText} disabled={busy.conn} /></div>
    </div>
  {:else if s.kind === 'mcp'}
    {@render setting(t('services.conn.oauth_checkbox'), oauth, (checked) => (oauth = checked))}
  {/if}
  {#if s.kind === 'mcp'}
    {@render setting(t('services.conn.auto_sync'), autoSync, (checked) => (autoSync = checked))}
  {/if}
</Card>

<Card>
  <div>
    <Button size="sm" onclick={() => (advanced = !advanced)}>{advanced ? '⌄' : '›'}  {t('services.conn.advanced')}</Button>
  </div>
  {#if advanced}
    {#if !isCLI(s) && !isStdio(s)}
      <div class="f"><span class="fl">{t('services.field.headers')}</span><Input label={t('services.field.headers')} mono size={12} height={76} bind:value={headersText} disabled={busy.conn} /></div>
    {/if}
    {@render setting(t('services.conn.redact_emails'), redactEmails, (checked) => (redactEmails = checked))}
    <div class="f"><span class="fl">{t('services.conn.redact_fields')}</span><Input label={t('services.conn.redact_fields')} mono placeholder="user.ssn, token" bind:value={redactFields} disabled={busy.conn} /></div>
    <div class="row"><span>{t('services.conn.raw_json')}</span><Button size="sm" onclick={copyJSON}>{t('services.conn.copy_json')}</Button></div>
  {/if}
</Card>

{#if error}<AlertBox tone="danger" title={t('services.conn.error_title')} detail={error} />{/if}
{#if pendingTargetChange}
  <AlertBox tone="warning" title={t('services.conn.target_change_title')} detail={t('services.conn.target_change_body')} />
{/if}
{#if dirty}
  <div class="foot">
    <span>{t('services.conn.unsaved')}</span>
    <Button disabled={busy.conn} onclick={hydrate}>{t('services.conn.discard')}</Button>
    <Button variant="primary" disabled={busy.conn} onclick={save}>{t('services.tool.save')}</Button>
  </div>
{/if}

{#snippet setting(label: string, checked: boolean, onchange: (checked: boolean) => void)}
  <div class="row"><span>{label}</span><Toggle {checked} {label} {onchange} disabled={busy.conn} /></div>
{/snippet}

<style>
  .two { display: flex; width: 100%; gap: 14px; }
  .f { display: flex; flex-direction: column; width: 100%; min-width: 0; gap: 5px; }
  .f.g { flex: 1 1 0; }
  .fl { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
  .kv { display: flex; flex-direction: column; width: 100%; gap: 2px; }
  .row, .foot { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 8px; font-size: 12.5px; color: var(--sail-ink-body); }
  .foot { position: sticky; bottom: 0; z-index: 2; padding: 10px 24px; border-top: 1px solid var(--sail-divider); background: var(--sail-bg-surface); }
  .foot span { flex: 1; color: var(--sail-ink-muted); }
</style>
