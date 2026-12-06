<script lang="ts">
  // renderLogsFilterBar: search, protocol / decision segmented, repo / service selects, toggles.
  import { t } from '$lib/i18n'
  import { Button, Card, Checkbox, SearchField, Segmented, Select } from '$lib/sail'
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
      <Checkbox bind:checked={st.configOnly} text={t('ops.config-only')} />
      <Checkbox bind:checked={st.showHandshakes} text={t('ops.show-handshakes')} />
      {#if st.hasActiveFilters}
        <Button size="sm" onclick={() => st.resetFilters()}>{t('ops.reset')}</Button>
      {/if}
      <span class="count tnum">{filtered} / {total}</span>
    </div>
  </div>
</Card>

<style>
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-3); }
  .left, .right { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sail-space-3); }
  .right { gap: var(--sail-space-3); }
  .search { width: 220px; }
  .field { display: flex; align-items: center; gap: var(--sail-space-1_5); }
  .label { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .sel { min-width: 132px; display: flex; }
  .sel :global(.wrap) { flex: 1; }
  .count { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
</style>
