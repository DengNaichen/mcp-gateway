<script lang="ts">
  import type { Snippet } from 'svelte'
  import { t } from '../../core/i18n.js'
  import Icon from '../../core/Icon.svelte'
  import { Badge, DescSummary } from '../../sail/index.js'
  import type { ServiceRowModel } from './model.js'

  let { row, noDivider = false, onopen, icon, identity, actions }: {
    row: ServiceRowModel; noDivider?: boolean; onopen: () => void; icon?: Snippet; identity?: Snippet; actions?: Snippet
  } = $props()
  const r = $derived(row.readiness)
  const live = $derived(r.kind === 'ready' || r.kind === 'no_open_tools')
  const countText = $derived(t('services.row.tools_open', row.counts.enabled, row.counts.total))
  const unverifiedPrefix = $derived(t('readiness.unverified.row_prefix'))
</script>

<div
  class="row"
  class:divider={!noDivider}
  class:off={!row.enabled}
  role="link"
  tabindex="0"
  aria-label={t('services.row.open_detail', row.name)}
  onclick={onopen}
  onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), onopen())}
>
  <div class="lead">
    {@render icon?.()}
    <div class="id">
      <div class="line1">
        <span class="name ellipsis">{row.name}</span>
        {@render identity?.()}
      </div>
      <div class="line2">
        {#if r.kind === 'missing_credentials'}
          <span class="word danger">{t('common.missing_credentials')}</span>
          <span class="vars mono">{r.missingVars.join(', ')}</span>
          {#if r.supportsOAuth}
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
            <span class="grow"><DescSummary raw={row.description ?? ''} emptyFallback={row.target} maxLines={1} /></span>
          {/if}
        {:else if row.showTarget}
          <span class="target mono" title={row.target}>{row.target}</span>
        {:else}
          <span class="grow"><DescSummary raw={row.description ?? ''} emptyFallback={row.target} maxLines={1} /></span>
        {/if}
      </div>
    </div>
  </div>

  <div class="trail">
    {@render actions?.()}
    <span class="count tnum" class:stale={!live} title={live ? t('services.row.count_tooltip_open') : t('services.row.count_tooltip_stale')}>{countText}</span>
    <span class="access">
      {#if row.enabled && row.counts.writable > 0}
        <Badge tone="warning" label={t('common.write_badge', row.counts.writable)} />
      {:else if row.enabled && row.counts.enabled > 0}
        <Badge tone="neutral" label={t('services.tools.filter_read_only')} />
      {:else if !row.enabled}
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
