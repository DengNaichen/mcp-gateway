<script lang="ts">
  import { untrack } from 'svelte'
  // settings/model.go renderProfileDialog: 580px dialog, form rows, ping result, delete confirm.
  import { Modal, Button, AlertBox, QuietStatus, Spinner, TextInput } from '@mcp-gateway/ui/sail'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import type { ModelProfile } from '$data/types'
  import { pingModel } from '$data/settings'
  import { displayEndpoint, minTools, maxTools, minTimeout, maxTimeout, newProfileTools, newProfileTimeout } from './lib'

  export type SaveInput = { id: string; base_url: string; model: string; max_tools: number; timeout_seconds: number; apiKey: string; clearKey: boolean }

  let { profile, credentialsPersistent, onsave, ondelete, onclose }: {
    profile: ModelProfile
    credentialsPersistent: boolean
    onsave: (v: SaveInput) => Promise<void>
    ondelete: (id: string) => Promise<void>
    onclose: () => void
  } = $props()

  // The parent remounts this dialog per open ({#key}), so the form seeds once.
  const initial = untrack(() => profile)
  const isNew = initial.id === ''
  const shownURL = displayEndpoint(initial.base_url)
  let open = $state(true)
  let baseURL = $state(shownURL)
  let model = $state(initial.model)
  let apiKey = $state('')
  let timeout = $state(String(isNew ? newProfileTimeout : initial.timeout_seconds))
  let tools = $state(String(isNew ? newProfileTools : initial.max_tools))
  let showAdvanced = $state(false)
  let clearKey = $state(false)
  let busy = $state(false)
  let confirmDelete = $state(false)
  let err = $state('')
  let ping = $state<{ running: boolean; ok: boolean; text: string }>({ running: false, ok: false, text: '' })

  // A late save/ping answer must never land after the dialog closed.
  let alive = true
  $effect(() => () => { alive = false })
  $effect(() => { if (!open) onclose() })

  const keyHint = $derived(
    clearKey ? t('settings.profile.key_hint.clearing')
    : profile.key_configured && credentialsPersistent ? t('settings.profile.key_hint.saved')
    : profile.key_configured ? t('settings.profile.key_hint.memory')
    : credentialsPersistent ? t('settings.profile.key_hint.new')
    : t('settings.profile.key_hint.new_memory'),
  )

  function formSettings() {
    const base = baseURL.trim()
    const m = model.trim()
    if (!base || !m) { err = t('settings.profile.err_required'); return null }
    const nt = Number(tools.trim()), nto = Number(timeout.trim())
    if (!/^\d+$/.test(tools.trim()) || !/^\d+$/.test(timeout.trim()) || nt < minTools || nt > maxTools || nto < minTimeout || nto > maxTimeout) {
      showAdvanced = true
      err = t('settings.profile.err_range'); return null
    }
    err = ''
    return { base_url: !isNew && base === shownURL ? profile.base_url : base, model: m, max_tools: nt, timeout_seconds: nto }
  }

  async function runPing() {
    const settings = formSettings()
    if (!settings || ping.running) return
    ping = { running:true, ok:false, text:'' }
    try {
      const r = await pingModel(settings, profile.id, apiKey.trim(), clearKey && !apiKey.trim())
      if (alive) ping = r.kind === 'ok' ? {running:false, ok:true, text:t('settings.profile.ping_ok',r.model,r.durationMs)}
        : {running:false, ok:false, text:'message' in r ? String(r.message) : t('settings.profile.ping_failed')}
    } catch (error) { if (alive) ping = {running:false,ok:false,text:String(error)} }
  }
  async function save() {
    const settings = formSettings()
    if (!settings || busy) return
    busy = true
    try { await onsave({id:profile.id,...settings,apiKey:apiKey.trim(),clearKey:clearKey && !apiKey.trim()}) }
    catch (error) { err = String(error) }
    finally { busy = false }
  }
  async function del() {
    if (!confirmDelete) { confirmDelete = true; return }
    if (busy) return
    busy = true
    try { await ondelete(profile.id) } catch (error) { err = String(error) }
    finally { busy = false }
  }
</script>

<Modal bind:open width={580} padded={false}>
  <div class="head"><span class="title">{isNew ? t('settings.profile.title_new') : t('settings.profile.title_edit')}</span></div>

  <div class="form">
    <div class="field first">
      <span class="lab">{t('settings.profile.base_url')}</span>
      <div class="col"><div class="ctl"><TextInput bind:value={baseURL} mono placeholder="https://api.example.com/v1" disabled={busy} /></div></div>
    </div>
    <div class="field">
      <span class="lab">{t('settings.profile.model')}</span>
      <div class="col"><div class="ctl"><TextInput bind:value={model} mono placeholder="model-id" disabled={busy} /></div></div>
    </div>
    <div class="field">
      <span class="lab">{t('settings.profile.api_key')}</span>
      <div class="col">
        <div class="ctl">
          <TextInput type="password" bind:value={apiKey} placeholder={profile.key_configured && !clearKey ? '••••••••' : 'sk-…'} disabled={busy} oninput={() => { if (apiKey !== '') clearKey = false }} />
          {#if profile.key_configured && !clearKey && apiKey === ''}
            <Button size="sm" disabled={busy} onclick={() => (clearKey = true)}>{t('settings.profile.clear_key')}</Button>
          {/if}
        </div>
        <span class="hint">{keyHint}</span>
      </div>
    </div>
    <div class="field adv-row">
      <button type="button" class="adv-toggle" aria-expanded={showAdvanced} onclick={() => (showAdvanced = !showAdvanced)}>
        <span>{t('settings.profile.advanced_params')}</span>
        <span class="adv-right">
          {#if !showAdvanced}<span class="adv-summary mono tnum">{timeout}s · {tools}</span>{/if}
          <span aria-hidden="true">{showAdvanced ? '▾' : '▸'}</span>
        </span>
      </button>
    </div>
    {#if showAdvanced}
      <div class="field">
        <span class="lab">{t('settings.model.timeout')}</span>
        <div class="col"><div class="ctl"><TextInput bind:value={timeout} mono width={96} disabled={busy} /><span class="unit">{t('settings.profile.seconds')}</span></div></div>
      </div>
      <div class="field">
        <span class="lab">{t('settings.profile.max_tools')}</span>
        <div class="col"><div class="ctl"><TextInput bind:value={tools} mono width={96} disabled={busy} /></div></div>
      </div>
    {/if}
  </div>

  {#if err}<div class="err"><AlertBox tone="danger" detail={err} /></div>{/if}

  <div class="foot">
    {#if !isNew}
      <Button variant="danger" disabled={busy} onclick={del}>{confirmDelete ? t('settings.profile.confirm_delete') : t('settings.profile.delete')}</Button>
    {/if}
    {#if ping.running}
      <Spinner />
    {:else if ping.text}
      <div class="ping"><QuietStatus label={ping.text} dotColor={ping.ok ? 'var(--sail-success-ink)' : 'var(--sail-danger-ink)'} textColor={ping.ok ? 'var(--sail-success-ink)' : 'var(--sail-danger-ink)'} /></div>
    {/if}
    <span class="grow"></span>
    <Button disabled={busy} onclick={() => (open = false)}>{t('settings.profile.cancel')}</Button>
    <Button disabled={busy || ping.running} onclick={runPing}>{ping.running ? t('settings.profile.testing') : t('settings.profile.test')}</Button>
    <Button variant="primary" disabled={busy} onclick={save}>{busy ? t('settings.profile.saving') : t('settings.profile.save')}</Button>
  </div>
</Modal>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-4) var(--sail-space-5); border-bottom: 1px solid var(--sail-divider); }
  .title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); }
  .form { display: flex; flex-direction: column; width: 100%; padding: var(--sail-space-1_5) 0; overflow: auto; }
  .field { display: flex; align-items: flex-start; width: 100%; padding: var(--sail-space-3) var(--sail-space-5); gap: var(--sail-space-4); border-top: 1px solid var(--sail-divider); }
  .field.first { border-top: 0; }
  .lab { width: 120px; flex-shrink: 0; padding-top: var(--sail-space-1_5); font-size: var(--sail-text-sm); color: var(--sail-ink-strong); white-space: nowrap; }
  .col { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1_5); }
  .ctl { display: flex; align-items: center; width: 100%; gap: var(--sail-space-2); }
  .hint { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .unit { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .adv-row { padding: var(--sail-space-2_5) var(--sail-space-5); }
  .adv-toggle {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: var(--sail-space-2) var(--sail-space-3);
    border: 1px solid var(--sail-border);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-subtle);
    color: var(--sail-ink-muted);
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    text-align: left;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .adv-toggle:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .adv-toggle:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .adv-right { display: inline-flex; align-items: center; gap: var(--sail-space-2); }
  .adv-summary { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
  .err { width: 100%; padding: 0 var(--sail-space-5) var(--sail-space-3); }
  .foot { display: flex; align-items: center; width: 100%; padding: var(--sail-space-3) var(--sail-space-5) var(--sail-space-4); gap: var(--sail-space-2); border-top: 1px solid var(--sail-divider); }
  .grow { flex: 1 1 0; }
  .ping { min-width: 0; flex: 0 1 auto; overflow: hidden; }
  .ping :global(.q) { white-space: normal; }
</style>
