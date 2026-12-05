<script lang="ts">
  import { untrack } from 'svelte'
  // settings/model.go renderProfileDialog: 580px dialog, form rows, ping result, delete confirm.
  import { Modal, Button, AlertBox, QuietStatus } from '$lib/sail'
  import { t } from '$lib/i18n'
  import type { ModelProfile } from '$lib/mock/types'
  import { pingModel } from '$lib/mock/settings'
  import Input from './Input.svelte'
  import { displayEndpoint, minTools, maxTools, minTimeout, maxTimeout, newProfileTools, newProfileTimeout } from './lib'

  export type SaveInput = { id: string; base_url: string; model: string; max_tools: number; timeout_seconds: number; apiKey: string; clearKey: boolean }

  let { profile, credentialsPersistent, onsave, ondelete, onclose }: {
    profile: ModelProfile
    credentialsPersistent: boolean
    onsave: (v: SaveInput) => void
    ondelete: (id: string) => void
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
      err = t('settings.profile.err_range'); return null
    }
    err = ''
    return { base_url: !isNew && base === shownURL ? profile.base_url : base, model: m, max_tools: nt, timeout_seconds: nto }
  }

  function runPing() {
    const s = formSettings()
    if (!s) return
    ping = { running: true, ok: false, text: '' }
    setTimeout(() => {
      if (!alive) return
      const r = pingModel(s)
      ping = r.kind === 'error' ? { running: false, ok: false, text: r.message }
        : r.kind === 'no_answer' ? { running: false, ok: false, text: t('settings.profile.ping_failed') }
        : { running: false, ok: true, text: t('settings.profile.ping_ok', r.model, r.durationMs) }
    }, 800)
  }

  function save() {
    const s = formSettings()
    if (!s) return
    busy = true
    setTimeout(() => {
      if (!alive) return
      busy = false
      if (/savefail/i.test(s.base_url)) { err = 'save model profile: 502 bad gateway'; return }
      const key = apiKey.trim()
      onsave({ id: profile.id, ...s, apiKey: key, clearKey: clearKey && key === '' })
    }, 500)
  }

  function del() {
    if (!confirmDelete) { confirmDelete = true; return }
    busy = true
    setTimeout(() => { if (alive) { busy = false; ondelete(profile.id) } }, 500)
  }
</script>

<Modal bind:open width={580} padded={false}>
  <div class="head"><span class="title">{isNew ? t('settings.profile.title_new') : t('settings.profile.title_edit')}</span></div>

  <div class="form">
    <div class="field first">
      <span class="lab">{t('settings.profile.base_url')}</span>
      <div class="col"><div class="ctl"><Input bind:value={baseURL} mono placeholder="https://api.example.com/v1" disabled={busy} /></div></div>
    </div>
    <div class="field">
      <span class="lab">{t('settings.profile.model')}</span>
      <div class="col"><div class="ctl"><Input bind:value={model} mono placeholder="model-id" disabled={busy} /></div></div>
    </div>
    <div class="field">
      <span class="lab">{t('settings.profile.api_key')}</span>
      <div class="col">
        <div class="ctl">
          <Input type="password" bind:value={apiKey} placeholder={profile.key_configured && !clearKey ? '••••••••' : 'sk-…'} disabled={busy} oninput={() => { if (apiKey !== '') clearKey = false }} />
          {#if profile.key_configured && !clearKey && apiKey === ''}
            <Button size="sm" disabled={busy} onclick={() => (clearKey = true)}>{t('settings.profile.clear_key')}</Button>
          {/if}
        </div>
        <span class="hint">{keyHint}</span>
      </div>
    </div>
    <div class="field">
      <span class="lab">{t('settings.model.timeout')}</span>
      <div class="col"><div class="ctl"><Input bind:value={timeout} mono width={96} disabled={busy} /><span class="unit">{t('settings.profile.seconds')}</span></div></div>
    </div>
    <div class="field">
      <span class="lab">{t('settings.profile.max_tools')}</span>
      <div class="col"><div class="ctl"><Input bind:value={tools} mono width={96} disabled={busy} /></div></div>
    </div>
  </div>

  {#if err}<div class="err"><AlertBox tone="danger" detail={err} /></div>{/if}

  <div class="foot">
    {#if !isNew}
      <Button variant="danger" disabled={busy} onclick={del}>{confirmDelete ? t('settings.profile.confirm_delete') : t('settings.profile.delete')}</Button>
    {/if}
    {#if ping.running}
      <span class="spin"></span>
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
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 16px 20px; border-bottom: 1px solid var(--sail-divider); }
  .title { font-size: 15px; font-weight: 700; color: var(--sail-ink-strong); }
  .form { display: flex; flex-direction: column; width: 100%; padding: 6px 0; overflow: auto; }
  .field { display: flex; align-items: flex-start; width: 100%; padding: 10px 20px; gap: 16px; border-top: 1px solid var(--sail-divider); }
  .field.first { border-top: 0; }
  .lab { width: 120px; flex-shrink: 0; padding-top: 8px; font-size: 13px; color: var(--sail-ink-strong); white-space: nowrap; }
  .col { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 6px; }
  .ctl { display: flex; align-items: center; width: 100%; gap: 8px; }
  .hint { font-size: 12px; color: var(--sail-ink-muted); }
  .unit { font-size: 12px; color: var(--sail-ink-muted); }
  .err { width: 100%; padding: 0 20px 12px; }
  .foot { display: flex; align-items: center; width: 100%; padding: 12px 20px 16px; gap: 8px; border-top: 1px solid var(--sail-divider); }
  .grow { flex: 1 1 0; }
  .ping { min-width: 0; flex: 0 1 auto; overflow: hidden; }
  .ping :global(.q) { white-space: normal; }
  .spin { width: 14px; height: 14px; border-radius: 999px; border: 2px solid var(--sail-border); border-top-color: var(--sail-accent); animation: spin 0.8s linear infinite; flex-shrink: 0; }
  @keyframes spin { to { transform: rotate(360deg); } }
</style>
