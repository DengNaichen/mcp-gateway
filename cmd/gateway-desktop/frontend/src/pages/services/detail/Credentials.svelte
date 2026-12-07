<script lang="ts">
  // Auth & credentials section:
  // external section label over a hairline-divided card-group.
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { AlertBox, Button, Modal, QuietStatus, TextInput } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { credentialEntryStatus, isCLI } from './model'
  import { actions, type View } from './store.svelte'
  import type { Busy } from './busy'

  let { v, busy, onprobe, onswitch }: { v: View; busy: Busy; onprobe: () => void; onswitch: () => void } = $props()

  let values = $state<Record<string, string>>({})
  let error = $state('')
  let confirmClear = $state<{ kind: 'oauth' } | { kind: 'cred'; name: string } | null>(null)
  let clearing = $state(false)

  const s = $derived(v.server)
  const cs = $derived(v.creds)
  const cli = $derived(isCLI(s))
  const isOAuth = $derived(!!cs.oauth?.enabled)
  const pending = $derived(Object.fromEntries(Object.entries(values).filter(([, x]) => x !== '')))
  const pendingCount = $derived(Object.keys(pending).length)
  const hasAuthHeader = $derived((s.headers?.Authorization ?? '').trim() !== '')
  const authorized = $derived(!!cs.oauth?.authorized)
  async function save(vals:Record<string,string>,testAfter:boolean){
    if(busy.credential||busy.conn)return
    busy.credential=true
    busy.conn=testAfter
    error=''
    try {
      await actions.saveCredentials(v,vals)
      values={}
      if(testAfter){
        const result=await actions.probe(v)
        if(!result.ok)throw new Error(result.message)
        toast(result.message)
      }else toast(t(Object.values(vals).every(value=>value==='')?'ops.credentials-cleared':'ops.service-credentials-saved'))
    }catch(cause){error=String(cause)}
    finally{busy.credential=busy.conn=false}
  }
  async function clearOAuth(reauthorize=false){
    if(busy.conn||busy.credential)return
    busy.credential=true
    error=''
    try{
      await actions.clearOAuth(v)
      if(reauthorize){
        const result=await actions.probe(v)
        if(!result.ok)throw new Error(result.message)
        toast(result.message)
      }else toast(t('ops.oauth-cleared'))
    }catch(cause){error=String(cause)}
    finally{busy.credential=false}
  }
  async function runConfirmedClear() {
    if (!confirmClear || clearing) return
    clearing = true
    const target = confirmClear
    try {
      if (target.kind === 'oauth') await clearOAuth(false)
      else await save({ [target.name]: '' }, false)
      confirmClear = null
    } finally {
      clearing = false
    }
  }
</script>

<section class="config-section">
  <div class="section-label">{t('services.conn.auth_title')}</div>
  <div class="card-group sail-elev-card">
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
              <Button size="sm" disabled={busy.credential || busy.conn} onclick={() => clearOAuth(true)}>{t('ops.oauth-reauth')}</Button>
              <button type="button" class="danger-ghost" disabled={busy.credential || busy.conn} onclick={() => (confirmClear = { kind: 'oauth' })}>{t('ops.oauth-clear')}</button>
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
          <TextInput type="password" disabled={busy.credential} placeholder={t('ops.credential-placeholder')} bind:value={() => values[e.name] ?? "", (x) => (values[e.name] = x)} />
        </div>
        <QuietStatus label={st.label} dotColor={st.dot} textColor={st.text} />
        <button type="button" class="danger-ghost" disabled={busy.credential || !e.saved} onclick={() => (confirmClear = { kind: 'cred', name: e.name })}>{t('ops.clear')}</button>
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

<Modal open={confirmClear !== null} width={420} onclose={() => { if (!clearing) confirmClear = null }}>
  {#if confirmClear}
    <span class="confirm-title">
      {confirmClear.kind === 'oauth'
        ? t('ops.oauth-clear-confirm-title')
        : t('ops.clear-credential-confirm-title', confirmClear.name)}
    </span>
    <span class="confirm-body">
      {confirmClear.kind === 'oauth'
        ? t('ops.oauth-clear-confirm-body')
        : t('ops.clear-credential-confirm-body')}
    </span>
    <div class="confirm-foot">
      <Button disabled={clearing} onclick={() => (confirmClear = null)}>{t('ops.cancel')}</Button>
      <Button variant="danger" loading={clearing} onclick={runConfirmedClear}>
        {confirmClear.kind === 'oauth' ? t('ops.oauth-clear') : t('ops.clear')}
      </Button>
    </div>
  {/if}
</Modal>

<style>
  .config-section { display: flex; flex-direction: column; width: 100%; }
  .section-label { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); margin-bottom: var(--sail-space-2); }
  .card-group { border-radius: var(--sail-radius-lg); background: var(--sail-bg-surface); overflow: hidden; }
  .cfg-row { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-3); padding: var(--sail-space-3) var(--sail-space-4); }
  .cfg-row + .cfg-row { border-top: 1px solid var(--sail-divider); }
  .cfg-key { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .oauth-left { display: flex; align-items: center; gap: var(--sail-space-3); flex-wrap: wrap; }
  .row-actions { display: flex; align-items: center; gap: var(--sail-space-2); flex-shrink: 0; }
  .danger-ghost {
    height: var(--sail-control-h-sm);
    padding: 0 var(--sail-space-3);
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: transparent;
    color: var(--sail-danger-ink);
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .danger-ghost:hover:not(:disabled) { background: var(--sail-danger-bg); }
  .danger-ghost:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .danger-ghost:disabled { opacity: 0.45; cursor: default; }

  .upgrade-row { background: var(--sail-bg-subtle); }
  .ut { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .uh { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .ud { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); overflow-wrap: anywhere; }

  .cred-row { gap: var(--sail-space-3); }
  .name { min-width: 120px; max-width: 200px; flex-shrink: 0; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .grow { flex: 1 1 0; min-width: 0; }
  .none { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .acts { justify-content: flex-end; gap: var(--sail-space-2); }
  .confirm-title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); }
  .confirm-body { font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); }
  .confirm-foot { display: flex; justify-content: flex-end; gap: var(--sail-space-2); }
</style>
