<script lang="ts">
  // renderLogsFilterBar: search, protocol / decision segmented, repo / service selects, toggles.
  import { t } from '$lib/i18n'
  import { Button, Card, SearchField, Segmented, Select } from '$lib/sail'
  import { logsState as st } from './state.svelte'

  let { repoOptions, serviceOptions, filtered, total }: { repoOptions: string[]; serviceOptions: string[]; filtered: number; total: number } = $props()
</script>

<Card>
  <div class="bar">
    <div class="left">
      <div class="search"><SearchField bind:value={st.query} placeholder={t('ops.search-logs-placeholder')} /></div>
      <Segmented options={[t('ops.filter-all'), 'MCP', 'HTTP', 'CLI']} bind:value={st.protocolIdx} />
      <Segmented options={[t('ops.filter-all'), 'allow', 'approve', 'deny']} bind:value={st.decisionIdx} />
      <div class="field">
        <span class="label">{t('ops.repo-label')}</span>
        <div class="sel"><Select options={repoOptions} bind:value={st.repoLabel} /></div>
      </div>
      <div class="field">
        <span class="label">{t('ops.services')}</span>
        <div class="sel"><Select options={serviceOptions} bind:value={st.serviceLabel} /></div>
      </div>
    </div>
    <div class="right">
      <label class="check"><input type="checkbox" bind:checked={st.configOnly} /><span>{t('ops.config-only')}</span></label>
      <label class="check"><input type="checkbox" bind:checked={st.showHandshakes} /><span>{t('ops.show-handshakes')}</span></label>
      {#if st.hasActiveFilters}
        <Button onclick={() => st.resetFilters()}>{t('ops.reset')}</Button>
      {/if}
      <span class="count">{filtered} / {total}</span>
    </div>
  </div>
</Card>

<style>
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; gap: 10px; }
  .left, .right { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
  .right { gap: 8px; }
  .search { width: 220px; }
  .field { display: flex; align-items: center; gap: 6px; }
  .label { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .sel { min-width: 132px; display: flex; }
  .sel :global(.wrap) { flex: 1; }
  .check { display: inline-flex; align-items: center; gap: 6px; font-size: 13.5px; color: var(--sail-ink-body); cursor: pointer; white-space: nowrap; }
  .check input { accent-color: var(--sail-accent); margin: 0; }
  .count { font-size: 12px; color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
