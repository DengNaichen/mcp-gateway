<script lang="ts">
  // renderLogsFilterBar: primary search + Decision quick filter + collapsible "More filters"
  // carrying the 5 low-frequency dimensions with an active count badge.
  import { t } from '../../core/i18n.js'
  import { Button, Card, Checkbox, SearchField, Segmented, Select } from '../../sail/index.js'

  let {
    query = $bindable(''), decisionIdx = $bindable(0), protocolIdx = $bindable(0), repoLabel = $bindable(''), serviceLabel = $bindable(''), configOnly = $bindable(false), showHandshakes = $bindable(false),
    hasActiveFilters, onreset, repoOptions, serviceOptions, filtered, total }: {
    query?: string; decisionIdx?: number; protocolIdx?: number; repoLabel?: string; serviceLabel?: string; configOnly?: boolean; showHandshakes?: boolean
    hasActiveFilters: boolean; onreset: () => void; repoOptions: string[]; serviceOptions: string[]; filtered: number; total: number } = $props()

  let expanded = $state(false)

  const extraActiveCount = $derived.by(() => {
    const all = t('ops.filter-all')
    let count = 0
    if (protocolIdx !== 0) count += 1
    if (repoLabel !== '' && repoLabel !== all) count += 1
    if (serviceLabel !== '' && serviceLabel !== all) count += 1
    if (configOnly) count += 1
    if (showHandshakes) count += 1
    return count
  })
</script>

<Card>
  <div class="wrap">
    <div class="bar">
      <div class="left">
        <div class="search"><SearchField bind:value={query} placeholder={t('ops.search-logs-placeholder')} /></div>
        <Segmented options={[t('ops.filter-all'), 'allow', 'approve', 'deny']} bind:value={decisionIdx} />
        <button
          type="button"
          class="more-toggle"
          class:active={expanded || extraActiveCount > 0}
          aria-expanded={expanded}
          onclick={() => (expanded = !expanded)}
        >
          <span>{t('ops.more-filters')}</span>
          {#if extraActiveCount > 0}<span class="pill tnum">{extraActiveCount}</span>{/if}
          <span class="caret" aria-hidden="true">{expanded ? '▾' : '▸'}</span>
        </button>
      </div>
      <div class="right">
        {#if hasActiveFilters || showHandshakes}
          <Button size="sm" onclick={onreset}>{t('ops.reset')}</Button>
        {/if}
        <span class="count tnum">{filtered} / {total}</span>
      </div>
    </div>

    {#if expanded}
      <div class="extra">
        <Segmented options={[t('ops.filter-all'), 'MCP', 'HTTP', 'CLI']} bind:value={protocolIdx} />
        <div class="field">
          <span class="label">{t('ops.repo-label')}</span>
          <div class="sel"><Select options={repoOptions} bind:value={repoLabel} /></div>
        </div>
        <div class="field">
          <span class="label">{t('ops.services')}</span>
          <div class="sel"><Select options={serviceOptions} bind:value={serviceLabel} /></div>
        </div>
        <Checkbox bind:checked={configOnly} text={t('ops.config-only')} />
        <Checkbox bind:checked={showHandshakes} text={t('ops.show-handshakes')} />
      </div>
    {/if}
  </div>
</Card>

<style>
  .wrap { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-3); }
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-3); }
  .left, .right { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sail-space-2); }
  .search { width: 240px; }
  .more-toggle {
    display: inline-flex;
    align-items: center;
    gap: var(--sail-space-1_5);
    height: var(--sail-control-h-md);
    padding: 0 var(--sail-space-3);
    border: 1px solid var(--sail-border);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-subtle);
    color: var(--sail-ink-body);
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    white-space: nowrap;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease), border-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .more-toggle:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .more-toggle.active { border-color: var(--sail-accent-border); background: var(--sail-accent-soft); color: var(--sail-accent); }
  .more-toggle:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .pill {
    min-width: 16px;
    height: 16px;
    padding: 0 4px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--sail-radius-pill);
    background: var(--sail-accent);
    color: var(--sail-on-accent);
    font-size: var(--sail-text-2xs);
    font-weight: var(--sail-weight-semibold);
    line-height: 1;
  }
  .caret { font-size: var(--sail-text-2xs); opacity: 0.75; }
  .extra {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--sail-space-3);
    padding-top: var(--sail-space-3);
    border-top: 1px solid var(--sail-divider);
  }
  .field { display: flex; align-items: center; gap: var(--sail-space-1_5); }
  .label { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .sel { min-width: 132px; display: flex; }
  .sel :global(.wrap) { flex: 1; }
  .count { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
</style>
