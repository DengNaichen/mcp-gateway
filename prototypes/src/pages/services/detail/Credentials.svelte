<script lang="ts">
  // RenderServerCredentials (services/credentials.go).
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { AlertBox, Button, Card, CardTitle, QuietStatus } from '$lib/sail'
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
  const subtitle = $derived(cli ? t('ops.credentials-cli-note') : cs.persistent ? t('ops.credentials-keychain-note') : t('ops.credentials-ephemeral-note'))
  const isOAuth = $derived(!!cs.oauth?.enabled)
  const pending = $derived(Object.fromEntries(Object.entries(values).filter(([, x]) => x !== '')))
  const pendingCount = $derived(Object.keys(pending).length)
  const hasAuthHeader = $derived((s.headers?.Authorization ?? '').trim() !== '')
  const authorized = $derived(!!cs.oauth?.authorized)
  const later = (ms: number, fn: () => void) => setTimeout(fn, ms)

  function refresh() {
    busy.credential = true
    later(400, () => { busy.credential = false })
  }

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

<Card>
  <CardTitle title={t('ops.service-credentials')} {subtitle} />
  {#if error}<AlertBox tone="danger" title={t('ops.credential-action-failed')} detail={error} />{/if}

  {#if cs.oauth_upgrade}
    <div class="upgrade">
      <div class="ut">
        <span class="uh">{t('ops.oauth-switch-title', cs.oauth_upgrade.title)}</span>
        <span class="ud">{t('ops.oauth-switch-desc', cs.oauth_upgrade.endpoint)}</span>
      </div>
      <span class="pri"><Button variant="primary" disabled={busy.credential || busy.conn} onclick={onswitch}>{busy.conn ? t('ops.oauth-switch-busy') : t('ops.oauth-switch-btn')}</Button></span>
    </div>
  {/if}

  {#if isOAuth}
    <div class="row">
      <span class="name mono">OAuth 2.0</span>
      <div class="status">
        {#if hasAuthHeader}
          <QuietStatus label={t('ops.oauth-header-override')} dotColor="var(--sail-warning-ink)" textColor="var(--sail-ink-muted)" />
        {:else if authorized}
          <QuietStatus label={t('ops.oauth-authorized')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-muted)" />
        {:else}
          <QuietStatus label={t('ops.oauth-unauthorized')} dotColor="var(--sail-danger-ink)" textColor="var(--sail-danger-ink)" />
        {/if}
      </div>
      {#if !hasAuthHeader}
        {#if authorized}
          <Button disabled={busy.credential || busy.conn} onclick={reauth}>{t('ops.oauth-reauth')}</Button>
          <Button disabled={busy.credential || busy.conn} onclick={clearOAuth}>{t('ops.oauth-clear')}</Button>
        {:else}
          <Button variant="primary" disabled={busy.credential || busy.conn} onclick={onprobe}>{busy.conn ? t('ops.oauth-waiting') : t('ops.oauth-login')}</Button>
        {/if}
      {/if}
    </div>
  {/if}

  {#if cs.credentials.length === 0 && !busy.credential && !isOAuth && !cs.oauth_upgrade}
    <span class="none">{t('ops.credentials-not-referenced')}</span>
  {/if}

  {#each cs.credentials as e (e.name)}
    {@const st = credentialEntryStatus(e, cs.persistent, cli)}
    <div class="row">
      <span class="name mono">{e.name}</span>
      <div class="grow">
        <Input type="password" disabled={busy.credential} placeholder={t('ops.credential-placeholder')} bind:value={() => values[e.name] ?? "", (x) => (values[e.name] = x)} />
      </div>
      <QuietStatus label={st.label} dotColor={st.dot} textColor={st.text} />
      <Button disabled={busy.credential || !e.saved} onclick={() => save({ [e.name]: '' }, false)}>{t('ops.clear')}</Button>
    </div>
  {/each}

  <div class="acts">
    <Button disabled={busy.credential} onclick={refresh}>{t('ops.refresh')}</Button>
    {#if cs.credentials.length > 0}
      <Button disabled={busy.credential || pendingCount === 0} onclick={() => save(pending, false)}>{t('ops.save-credentials')}</Button>
      <Button variant="primary" disabled={busy.credential || busy.conn || pendingCount === 0} onclick={() => save(pending, true)}>{busy.credential && busy.conn ? t('ops.verifying-connection') : t('ops.save-and-test')}</Button>
    {/if}
  </div>
</Card>

<style>
  .mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
  .upgrade { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 10px 12px; gap: 12px; border-radius: 7px; background: var(--sail-bg-subtle); border: 1px solid var(--sail-border); }
  .ut { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .uh { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-strong); }
  .ud { font-size: 11.5px; color: var(--sail-ink-muted); overflow-wrap: anywhere; }
  .pri :global(.btn) { height: auto; padding: 5px 11px; font-size: 12px; }
  .row { display: flex; align-items: center; width: 100%; gap: 10px; }
  .name { width: 220px; flex-shrink: 0; font-size: 12px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .status { display: flex; align-items: center; flex: 1 1 0; min-width: 0; }
  .grow { flex: 1 1 0; min-width: 0; }
  .none { font-size: 12px; color: var(--sail-ink-muted); }
  .acts { display: flex; align-items: center; justify-content: flex-end; width: 100%; gap: 8px; }
</style>
