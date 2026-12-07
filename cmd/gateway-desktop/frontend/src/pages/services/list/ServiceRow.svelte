<script lang="ts">
  // Service list row: clean identity + single status/description line,
  // quiet tool count + amber write pill (or faint read-only), contextual fix action only when needed, and chevron.
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { Badge, Button, DescSummary } from '@mcp-gateway/ui/sail'
  import { scenario } from '$data/scenario.svelte'
  import { rowAction } from '../readiness'
  import { cliDigestShort, isCli, serverTargetText } from './format'
  import { ls, runRowAction, type ListRow } from './model.svelte'
  import ServiceIcon from './ServiceIcon.svelte'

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
  const rowBusy = $derived(ls.busyKey === `row:${s.id}`)
  const target = $derived(serverTargetText(s))
  const countText = $derived(t('services.row.tools_open', counts.enabled, counts.total))

  function open() {
    route.go(`/app/services/${s.id}`)
  }
  function fix(e: MouseEvent) {
    e.stopPropagation()
    runRowAction(scenario(), row, act.action, () => route.go(`/app/services/${s.id}/config`))
  }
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
  <div class="lead">
    <ServiceIcon id={s.id} name={s.name} dotColor={r.dotColor} disabled={!s.enabled} />
    <div class="id">
      <div class="line1">
        <span class="name ellipsis">{s.name}</span>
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
  </div>

  <div class="trail">
    {#if act.action !== 'none'}
      <Button size="sm" loading={rowBusy} onclick={fix}>{act.label}</Button>
    {/if}
    <span class="count tnum" class:stale={!live} title={live ? t('services.row.count_tooltip_open') : t('services.row.count_tooltip_stale')}>{countText}</span>
    <span class="access">
      {#if s.enabled && counts.writable > 0}
        <Badge tone="warning" label={t('common.write_badge', counts.writable)} />
      {:else if s.enabled && counts.enabled > 0}
        <Badge tone="neutral" label={t('services.tools.filter_read_only')} />
      {:else if !s.enabled}
        <Badge tone="neutral" label={t('common.disabled')} />
      {/if}
    </span>
    <span class="chev"><Icon name="chevronRight" size={14} /></span>
  </div>
</div>

<style>
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-4);
    cursor: pointer;
    outline: none;
    contain: layout style paint;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .row.divider { border-bottom: 1px solid var(--sail-divider); }
  .row:hover { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .row:focus-visible { box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .lead { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: var(--sail-space-3); }
  .id { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .line1 { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; }
  .name { font-size: var(--sail-text-md); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .off .name { color: var(--sail-ink-faint); }
  .sha { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; flex-shrink: 0; }
  .line2 { display: flex; align-items: baseline; gap: var(--sail-space-1_5); min-width: 0; }
  .word { flex-shrink: 0; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); white-space: nowrap; }
  .danger { color: var(--sail-danger-ink); }
  .warning { color: var(--sail-warning-ink); }
  .vars { flex-shrink: 0; font-size: var(--sail-text-xs); color: var(--sail-ink-strong); white-space: nowrap; }
  .vars.faint { flex-shrink: 1; min-width: 0; color: var(--sail-ink-faint); overflow: hidden; text-overflow: ellipsis; }
  .hint { font-size: var(--sail-text-xs); white-space: nowrap; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .hint.nogrow { flex-shrink: 0; }
  .muted { color: var(--sail-ink-muted); }
  .faint { color: var(--sail-ink-faint); }
  .detail { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .off .detail { color: var(--sail-ink-faint); }
  .grow { flex: 1 1 0; min-width: 0; display: block; }
  .off .grow :global(.sum) { color: var(--sail-ink-faint); }
  .target { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .off .target { color: var(--sail-ink-faint); }

  .trail { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-3); }
  .count { min-width: 84px; text-align: right; flex-shrink: 0; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .count.stale { color: var(--sail-ink-faint); }
  .access { display: inline-flex; align-items: center; justify-content: flex-end; min-width: 64px; flex-shrink: 0; }
  .chev { display: inline-flex; color: var(--sail-ink-faint); flex-shrink: 0; }
  .row:hover .chev { color: var(--sail-ink-muted); }
</style>
