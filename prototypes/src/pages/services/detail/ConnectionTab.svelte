<script lang="ts">
  // renderServiceConnectionTab (services/connection.go): connection form / JSON
  // card plus the credentials card (first when the service references any).
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { AlertBox, Button, Card, CardTitle, KeyValueRow, Segmented } from '$lib/sail'
  import type { Server } from '$lib/mock/types'
  import { isCLI, isStdio, targetText } from './model'
  import { actions, type View } from './store.svelte'
  import type { Busy } from './busy'
  import Credentials from './Credentials.svelte'
  import Input from './Input.svelte'
  import Check from './Check.svelte'

  let {
    v, busy, connMode = $bindable(0), onprobe, onswitch,
  }: { v: View; busy: Busy; connMode?: number; onprobe: () => void; onswitch: () => void } = $props()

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
  let rawJSON = $state('')
  let error = $state('')

  function hydrate() {
    const x = s
    name = x.name; desc = x.description; endpoint = x.endpoint; command = x.command ?? ''; workDir = x.work_dir ?? ''
    argsText = x.args?.length ? pretty(x.args) : '[]'
    envText = x.env && Object.keys(x.env).length ? pretty(x.env) : '{}'
    headersText = x.headers && Object.keys(x.headers).length ? pretty(x.headers) : '{}'
    oauth = !!x.oauth; redactEmails = !!x.redact_emails; redactFields = (x.redact_fields ?? []).join(', ')
    rawJSON = pretty(x); error = ''
  }
  hydrate()

  const credsFirst = $derived(v.creds.credentials.length > 0 || !!v.creds.oauth || !!v.creds.oauth_upgrade)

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
      if (connMode === 1) return targetChanged(s, JSON.parse(rawJSON) as Server)
      return targetChanged(s, build())
    } catch { return false }
  })

  function toMode(i: number) {
    if (i !== 1) return
    try { rawJSON = pretty(build()) } catch { rawJSON = pretty(s) }
  }

  function clearedMessage(msg: string): string {
    if (!pendingTargetChange) return msg
    const names = [...v.creds.credentials.filter((e) => e.saved).map((e) => e.name), ...(v.creds.oauth?.authorized ? ['OAuth'] : [])]
    if (names.length === 0) return msg
    for (const n of v.creds.credentials.filter((e) => e.saved)) actions.saveCredentials(v, { [n.name]: '' })
    if (v.creds.oauth?.authorized) actions.clearOAuth(v)
    return t('services.toast.credentials_cleared', msg, names.join(', '))
  }

  function saveForm(test: boolean) {
    if (busy.conn) return
    error = ''
    try { build() } catch (e) { error = (e as Error).message; return }
    busy.conn = true
    if (test && build().oauth) toast(t('services.toast.oauth_opened', name.trim()))
    setTimeout(() => {
      let msg: string
      if (test) {
        const r = actions.probe(v)
        actions.applyProbe(v, r)
        if (!r.ok) { busy.conn = false; error = `${r.message}\n${r.check.detail ?? ''}`.trim(); return }
        msg = r.message || t('services.toast.conn_saved_tested')
      } else {
        msg = clearedMessage(t('services.toast.conn_saved'))
      }
      busy.conn = false
      toast(msg)
    }, test ? 1000 : 600)
  }

  function saveJSON() {
    if (busy.conn) return
    error = ''
    try { JSON.parse(rawJSON) } catch (e) { error = t('services.err.json_invalid', (e as Error).message); return }
    busy.conn = true
    setTimeout(() => {
      busy.conn = false
      toast(clearedMessage(t('services.toast.json_saved')))
    }, 600)
  }
</script>

{#snippet credCard()}
  <Credentials {v} {busy} {onprobe} {onswitch} />
{/snippet}

{#if credsFirst}{@render credCard()}{/if}

<Card>
  <CardTitle title={t('services.tabs.connection')} subtitle={t('services.conn.subtitle')}>
    {#snippet right()}
      <Segmented options={[t('services.conn.mode_form'), t('services.conn.mode_json')]} bind:value={connMode} onchange={toMode} />
    {/snippet}
  </CardTitle>

  {#if error}<AlertBox tone="danger" title={t('services.conn.error_title')} detail={error} />{/if}

  {#if connMode === 1}
    <div class="f">
      <span class="fl">{t('services.conn.json_section')}</span>
      <Input mono size={12} height={300} bind:value={rawJSON} />
    </div>
  {:else}
    <div class="two">
      <div class="f g"><span class="fl">{t('services.field.display_name')}</span><Input bind:value={name} /></div>
      <div class="f g"><span class="fl">{t('services.field.description')}</span><Input bind:value={desc} /></div>
    </div>

    {#if isCLI(s)}
      <div class="kv">
        <KeyValueRow key={t('services.cli.command_label')} value={targetText(s)} mono />
        <KeyValueRow key="SHA-256" value={(s.command_sha256 ?? '').toLowerCase()} mono />
        <KeyValueRow key={t('services.field.env')} value={'GH_TOKEN = ${GH_TOKEN}'} mono />
      </div>
      <span class="note">{t('services.cli.pin_note')}</span>
    {:else if isStdio(s)}
      <div class="two">
        <div class="f g"><span class="fl">{t('services.field.command')}</span><Input mono bind:value={command} /></div>
        <div class="f g"><span class="fl">{t('services.field.workdir')}</span><Input mono bind:value={workDir} /></div>
      </div>
      <div class="two">
        <div class="f g"><span class="fl">{t('services.field.args')}</span><Input mono size={12} height={104} bind:value={argsText} /></div>
        <div class="f g"><span class="fl">{t('services.field.env')}</span><Input mono size={12} height={104} bind:value={envText} /></div>
      </div>
    {:else}
      <div class="f">
        <span class="fl">{s.kind === 'mcp' ? 'Endpoint URL' : 'Base URL'}</span>
        <Input mono bind:value={endpoint} />
      </div>
      <div class="f">
        <span class="fl">{t('services.field.headers')}</span>
        <Input mono size={12} height={104} bind:value={headersText} />
      </div>
      {#if s.kind === 'mcp'}
        <div class="oauth">
          <Check bind:checked={oauth} label={t('services.conn.oauth_checkbox')} />
          {#if oauth}<span class="hint">{t('services.conn.oauth_header_hint')}</span>{/if}
        </div>
      {/if}
    {/if}

    <div class="redact">
      <Check bind:checked={redactEmails} label={t('services.conn.redact_emails')} />
      <div class="rf">
        <span class="rl">{t('services.conn.redact_fields')}</span>
        <div class="grow"><Input mono placeholder="user.ssn, token" bind:value={redactFields} /></div>
      </div>
    </div>
  {/if}

  {#if pendingTargetChange}
    <AlertBox tone="warning" title={t('services.conn.target_change_title')} detail={t('services.conn.target_change_body')} />
  {/if}

  <div class="foot">
    <Button disabled={busy.conn} onclick={hydrate}>{t('common.reset')}</Button>
    {#if connMode === 1}
      <Button variant="primary" disabled={busy.conn} onclick={saveJSON}>{t('services.conn.save_json')}</Button>
    {:else}
      <Button disabled={busy.conn} onclick={() => saveForm(false)}>{t('services.conn.save_only')}</Button>
      <Button variant="primary" disabled={busy.conn} onclick={() => saveForm(true)}>{busy.conn ? t('services.conn.testing') : t('services.conn.save_and_test')}</Button>
    {/if}
  </div>
</Card>

{#if !credsFirst}{@render credCard()}{/if}

<style>
  .two { display: flex; width: 100%; gap: 14px; }
  .f { display: flex; flex-direction: column; width: 100%; min-width: 0; gap: 5px; }
  .f.g { flex: 1 1 0; }
  .fl { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
  .kv { display: flex; flex-direction: column; width: 100%; gap: 2px; }
  .note { font-size: 11.5px; line-height: 1.45; color: var(--sail-ink-muted); }
  .oauth { display: flex; flex-wrap: wrap; align-items: center; width: 100%; gap: 10px; }
  .hint { font-size: 11.5px; color: var(--sail-ink-muted); }
  .redact { display: flex; align-items: center; width: 100%; gap: 14px; }
  .rf { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: 8px; }
  .rl { flex-shrink: 0; font-size: 12px; color: var(--sail-ink-muted); }
  .grow { flex: 1 1 0; min-width: 0; }
  .foot { display: flex; align-items: center; justify-content: flex-end; width: 100%; padding-top: 6px; gap: 8px; }
</style>
