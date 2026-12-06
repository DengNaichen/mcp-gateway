<script lang="ts">
  // Auth & credentials section aligned with service-detail.html:
  // external section label over a hairline-divided card-group.
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { AlertBox, Button, QuietStatus } from '$lib/sail'
  import { credentialEntryStatus, isCLI } from './model'
  import { actions, type View } from './store.svelte'
  import type { Busy } from './busy'
  import Input from './Input.svelte'

  let { v, busy, onprobe, onswitch }: { v: View; busy: Busy; onprobe: () => void; onswitch: () => void } = $props()

  let values = $state<Record<string, string>>({})
  let error = $state('')

  const s = $derived(v.server)
  const cs = $derived(v.creds)
  const cli = $derived(isCLI(s))
  const isOAuth = $derived(!!cs.oauth?.enabled)
  const pending = $derived(Object.fromEntries(Object.entries(values).filter(([, x]) => x !== '')))
  const pendingCount = $derived(Object.keys(pending).length)
  const hasAuthHeader = $derived((s.headers?.Authorization ?? '').trim() !== '')
  const authorized = $derived(!!cs.oauth?.authorized)
  const later = (ms: number, fn: () => void) => setTimeout(fn, ms)

  function save(vals: Record<string, string>, testAfter: boolean) {
    busy.credential = true
    if (testAfter) busy.conn = true
    error = ''
    later(500, () => {
      actions.saveCredentials(v, vals)
      values = {}
      busy.credential = false
      if (!testAfter) {
        const isClear = Object.keys(vals).length === 1 && Object.values(vals).every((x) => x === '')
        toast(t(isClear ? 'ops.credentials-cleared' : 'ops.service-credentials-saved'))
        return
      }
      later(800, () => {
        const r = actions.probe(v)
        actions.applyProbe(v, r)
        busy.conn = false
        if (r.ok) toast(r.message || t('ops.credentials-saved-probe-passed'))
        else error = t('ops.credentials-saved-probe-failed', r.message)
      })
    })
  }

  function reauth() {
    if (busy.credential || busy.conn) return
    busy.credential = busy.conn = true
    error = ''
    toast(t('services.toast.oauth_opened', s.name))
    later(1400, () => {
      actions.clearOAuth(v)
      const r = actions.probe(v)
      actions.applyProbe(v, r)
      busy.credential = busy.conn = false
      toast(r.ok ? (r.message || t('ops.oauth-reauth-ok')) : t('ops.oauth-incomplete', r.message))
    })
  }

  function clearOAuth() {
    if (busy.credential || busy.conn) return
    busy.credential = true
    later(500, () => {
      actions.clearOAuth(v)
      busy.credential = false
      toast(t('ops.oauth-cleared'))
    })
  }
</script>

<section class="config-section">
  <div class="section-label">{t('services.conn.auth_title')}</div>
  <div class="card-group">
    {#if error}
      <div class="cfg-row">
        <AlertBox tone="danger" title={t('ops.credential-action-failed')} detail={error} />
      </div>
    {/if}

    {#if cs.oauth_upgrade}
      <div class="cfg-row upgrade-row">
        <div class="ut">
          <span class="uh">{t('ops.oauth-switch-title', cs.oauth_upgrade.title)}</span>
          <span class="ud">{t('ops.oauth-switch-desc', cs.oauth_upgrade.endpoint)}</span>
        </div>
        <Button size="sm" variant="primary" disabled={busy.credential || busy.conn} onclick={onswitch}>
          {busy.conn ? t('ops.oauth-switch-busy') : t('ops.oauth-switch-btn')}
        </Button>
      </div>
    {/if}

    {#if isOAuth}
      <div class="cfg-row">
        <div class="oauth-left">
          <span class="cfg-key">OAuth 2.0</span>
          {#if hasAuthHeader}
            <QuietStatus label={t('ops.oauth-header-override')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-ink-muted)" />
          {:else if authorized}
            <QuietStatus label={t('ops.oauth-authorized')} dotColor="var(--sail-success-dot)" textColor="var(--sail-success-ink)" />
          {:else}
            <QuietStatus label={t('ops.oauth-unauthorized')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-warning-ink)" />
          {/if}
        </div>
        {#if !hasAuthHeader}
          <div class="row-actions">
            {#if authorized}
              <Button size="sm" disabled={busy.credential || busy.conn} onclick={reauth}>{t('ops.oauth-reauth')}</Button>
              <button type="button" class="danger-ghost" disabled={busy.credential || busy.conn} onclick={clearOAuth}>{t('ops.oauth-clear')}</button>
            {:else}
              <Button size="sm" variant="primary" disabled={busy.credential || busy.conn} onclick={onprobe}>{busy.conn ? t('ops.oauth-waiting') : t('ops.oauth-login')}</Button>
            {/if}
          </div>
        {/if}
      </div>
    {/if}

    {#if cs.credentials.length === 0 && !busy.credential && !isOAuth && !cs.oauth_upgrade}
      <div class="cfg-row"><span class="none">{t('ops.credentials-not-referenced')}</span></div>
    {/if}

    {#each cs.credentials as e (e.name)}
      {@const st = credentialEntryStatus(e, cs.persistent, cli)}
      <div class="cfg-row cred-row">
        <span class="name mono">{e.name}</span>
        <div class="grow">
          <Input type="password" disabled={busy.credential} placeholder={t('ops.credential-placeholder')} bind:value={() => values[e.name] ?? "", (x) => (values[e.name] = x)} />
        </div>
        <QuietStatus label={st.label} dotColor={st.dot} textColor={st.text} />
        <button type="button" class="danger-ghost" disabled={busy.credential || !e.saved} onclick={() => save({ [e.name]: '' }, false)}>{t('ops.clear')}</button>
      </div>
    {/each}

    {#if cs.credentials.length > 0}
      <div class="cfg-row acts">
        <Button size="sm" disabled={busy.credential || pendingCount === 0} onclick={() => save(pending, false)}>{t('ops.save-credentials')}</Button>
        <Button size="sm" variant="primary" disabled={busy.credential || busy.conn || pendingCount === 0} onclick={() => save(pending, true)}>{busy.credential && busy.conn ? t('ops.verifying-connection') : t('ops.save-and-test')}</Button>
      </div>
    {/if}
  </div>
</section>

<style>
  .config-section { display: flex; flex-direction: column; width: 100%; }
  .section-label { font-size: 12px; font-weight: 600; color: var(--sail-ink-muted); margin-bottom: 8px; }
  .card-group { border: 1px solid var(--sail-surface-border); border-radius: 10px; background: var(--sail-bg-surface); box-shadow: var(--sail-card-shadow); overflow: hidden; }
  .cfg-row { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 12px; padding: 13px 16px; }
  .cfg-row + .cfg-row { border-top: 1px solid var(--sail-divider); }
  .cfg-key { font-size: 13px; font-weight: 500; color: var(--sail-ink-strong); }
  .oauth-left { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .row-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
  .danger-ghost { height: 28px; padding: 0 10px; border: 0; border-radius: 6px; background: transparent; color: var(--sail-danger-ink); font-size: 12.5px; font-weight: 500; }
  .danger-ghost:hover:not(:disabled) { background: var(--sail-danger-bg); }
  .danger-ghost:disabled { opacity: 0.4; cursor: default; }

  .upgrade-row { background: var(--sail-bg-subtle); }
  .ut { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .uh { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-strong); }
  .ud { font-size: 11.5px; color: var(--sail-ink-muted); overflow-wrap: anywhere; }

  .cred-row { gap: 10px; }
  .name { width: 200px; flex-shrink: 0; font-size: 12px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .grow { flex: 1 1 0; min-width: 0; }
  .none { font-size: 12.5px; color: var(--sail-ink-muted); }
  .acts { justify-content: flex-end; gap: 8px; }
</style>
