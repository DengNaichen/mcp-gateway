<script lang="ts">
  // renderServiceListRow + renderServiceRowTrailing + renderServiceRowStatusLine.
  import { route } from '$lib/router.svelte'
  import { t } from '$lib/i18n'
  import Icon from '$lib/Icon.svelte'
  import { Button, DescSummary, StatusDot, Toggle } from '$lib/sail'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { rowAction } from '../readiness'
  import { cliDigestShort, isCli, serverTargetText, serviceProtocolTag } from './format'
  import { ls, runRowAction, toggleEnabled, type ListRow } from './model.svelte'

  let { row, noDivider = false }: { row: ListRow; noDivider?: boolean } = $props()

  const s = $derived(row.server)
  const r = $derived(row.readiness)
  const eff = $derived(row.eff)
  const counts = $derived.by(() => {
    const enabled = eff.tools.filter((x) => x.enabled)
    const readOnly = enabled.filter((x) => x.read_only).length
    return { total: eff.tools.length, enabled: enabled.length, writable: enabled.length - readOnly }
  })
  const live = $derived(r.kind === 'ready' || r.kind === 'no_open_tools')
  const act = $derived(rowAction(r))
  const busy = $derived(ls.busy || ls.bulkBusy)
  const target = $derived(serverTargetText(s))
  const countText = $derived(
    t('services.row.tools_open', counts.enabled, counts.total) +
      (s.enabled && counts.writable > 0 ? t('services.row.writable', counts.writable) : ''),
  )

  function open() {
    route.go(`/app/services/${s.id}`)
  }
  function fix(e: MouseEvent) {
    e.stopPropagation()
    // fill_credentials opens the detail page on its connection tab (DetailSubtab = 1).
    runRowAction(scenario(), row, act.action, () => route.go(`/app/services/${s.id}/config`))
  }
  const stop = (e: Event) => e.stopPropagation()
  const unverifiedPrefix = $derived(t('readiness.unverified.row_prefix'))
</script>

<div
  class="row"
  class:divider={!noDivider}
  class:off={!s.enabled}
  role="link"
  tabindex="0"
  aria-label={t('services.row.open_detail', s.name)}
  onclick={open}
  onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), open())}
>
  <div class="id">
    <div class="line1">
      <StatusDot color={r.dotColor} />
      <span class="name">{s.name}</span>
      <span class="tag">{serviceProtocolTag(s)}</span>
      {#if isCli(s) && s.command_sha256}
        <span class="sha mono" title={s.command_sha256.toLowerCase()}>sha256:{cliDigestShort(s.command_sha256)}</span>
      {/if}
    </div>
    <div class="line2">
      {#if r.kind === 'missing_credentials'}
        <span class="word danger">{t('common.missing_credentials')}</span>
        <span class="vars mono">{r.missingVars.join(', ')}</span>
        {#if r.oauthUpgrade}
          <span class="hint muted">{t('services.row.supports_oauth')}</span>
        {:else}
          <span class="hint faint">{t('services.row.agent_will_fail')}</span>
        {/if}
      {:else if r.kind === 'oauth_required'}
        <span class="word" class:danger={r.badgeTone === 'danger'} class:warning={r.badgeTone !== 'danger'}>{r.badgeLabel}</span>
        <span class="detail">{r.rowSummary}</span>
      {:else if r.kind === 'connection_failed' || r.kind === 'invoke_failed'}
        <span class="word danger">{r.badgeLabel}</span>
        <span class="detail">{r.rowSummary}</span>
      {:else if r.kind === 'unverified'}
        <span class="word warning">{r.badgeLabel}</span>
        <span class="detail">{r.rowSummary.startsWith(unverifiedPrefix) ? unverifiedPrefix : r.rowSummary}</span>
      {:else if r.kind === 'no_open_tools'}
        <span class="word warning">{r.badgeLabel}</span>
        <span class="detail">{r.rowSummary}</span>
      {:else if r.kind === 'disabled'}
        {#if r.missingVars.length > 0}
          <span class="hint faint nogrow">{t('services.row.missing_creds_hint')}</span>
          <span class="vars faint mono">{r.missingVars.join(', ')}</span>
        {:else}
          <span class="grow"><DescSummary raw={s.description ?? ''} emptyFallback={target} maxLines={1} /></span>
        {/if}
      {:else if isCli(s)}
        <span class="target mono" title={target}>{target}</span>
      {:else}
        <span class="grow"><DescSummary raw={s.description ?? ''} emptyFallback={target} maxLines={1} /></span>
      {/if}
    </div>
  </div>

  <div class="trail">
    <span class="count tnum" class:stale={!live} title={live ? t('services.row.count_tooltip_open') : t('services.row.count_tooltip_stale')}>{countText}</span>
    <div class="slot">
      {#if act.action !== 'none'}
        <Button size="sm" disabled={busy} onclick={fix}>{act.label}</Button>
      {/if}
    </div>
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <span onclick={stop}>
      <Toggle
        checked={s.enabled}
        label={t('services.row.enable_switch', s.name)}
        disabled={ls.toggleBusyId === s.id}
        onchange={(v) => toggleEnabled(scenario(), s, v)}
      />
    </span>
    <span class="chev"><Icon name="chevronRight" size={14} /></span>
  </div>
</div>

<style>
  .row { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 13px 20px; gap: 14px; cursor: pointer; outline: none; }
  .row.divider { border-bottom: 1px solid var(--sail-divider); }
  .row:hover { background: var(--sail-bg-hover); }
  .row:focus-visible { box-shadow: inset 0 0 0 2px var(--sail-accent); }
  .id { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 4px; }
  .line1 { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .name { font-size: 13.5px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; }
  .off .name { color: var(--sail-ink-faint); }
  .tag { font-size: 11.5px; color: var(--sail-ink-faint); white-space: nowrap; }
  .sha { font-size: 11px; color: var(--sail-ink-faint); white-space: nowrap; }
  .line2 { display: flex; align-items: baseline; gap: 6px; min-width: 0; padding-left: 14.5px; }
  .word { flex-shrink: 0; font-size: 12.5px; font-weight: 600; white-space: nowrap; }
  .danger { color: var(--sail-danger-ink); }
  .warning { color: var(--sail-warning-ink); }
  .vars { flex-shrink: 0; font-size: 12px; color: var(--sail-ink-strong); white-space: nowrap; }
  .vars.faint { flex-shrink: 1; min-width: 0; color: var(--sail-ink-faint); overflow: hidden; text-overflow: ellipsis; }
  .hint { font-size: 12.5px; white-space: nowrap; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .hint.nogrow { flex-shrink: 0; }
  .muted { color: var(--sail-ink-muted); }
  .faint { color: var(--sail-ink-faint); }
  .detail { flex: 1 1 0; min-width: 0; font-size: 12.5px; line-height: 1.42; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .off .detail { color: var(--sail-ink-faint); }
  .grow { flex: 1 1 0; min-width: 0; display: block; }
  .off .grow :global(.sum) { color: var(--sail-ink-faint); }
  .target { flex: 1 1 0; min-width: 0; font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .off .target { color: var(--sail-ink-faint); }

  .trail { display: flex; align-items: center; flex-shrink: 0; gap: 10px; }
  .count { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .count.stale { color: var(--sail-ink-faint); }
  .slot { display: flex; justify-content: flex-end; width: 94px; }
  .chev { display: inline-flex; color: var(--sail-ink-faint); flex-shrink: 0; }
  .row:hover .chev { color: var(--sail-ink-muted); }
</style>
