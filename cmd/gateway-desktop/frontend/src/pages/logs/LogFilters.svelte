<script lang="ts">
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Checkbox, Segmented, Select } from '@mcp-gateway/ui/sail'
  import { FilterBar } from '@mcp-gateway/ui/views/logs'
  import { hostLabel } from './parse'
  import { DECISIONS, PROTOCOLS, logsState as st } from './state.svelte'

  let { repoOptions, serviceOptions, filtered, total }: {
    repoOptions: string[]; serviceOptions: string[]; filtered: number; total: number
  } = $props()
  const all = $derived(t('ops.filter-all'))
  const extraActiveCount = $derived([
    st.protocolIdx !== 0, st.repoLabel !== '' && st.repoLabel !== all,
    st.serviceLabel !== '' && st.serviceLabel !== all, st.configOnly, st.showHandshakes,
  ].filter(Boolean).length)

  function reset() {
    st.resetFilters()
    st.showHandshakes = false
  }
</script>

<FilterBar bind:query={st.query} placeholder={t('ops.search-logs-placeholder')} {filtered} {total}
  {extraActiveCount} onreset={st.hasActiveFilters || st.showHandshakes ? reset : undefined}>
  {#snippet primary()}
    {#if st.hostWindow}<span class="label" title={`${new Date(st.hostWindow.Since).toLocaleString()} – ${new Date(st.hostWindow.Until).toLocaleString()}`}>{hostLabel(st.hostWindow.RequestHost)} · 12h</span>{/if}
    <Segmented options={[all, ...DECISIONS.slice(1)]} bind:value={st.decisionIdx} />
  {/snippet}
  {#snippet extra()}
    <Segmented options={[all, ...PROTOCOLS.slice(1).map(id => id.toUpperCase())]} bind:value={st.protocolIdx} />
    <div class="field">
      <span class="label">{t('ops.repo-label')}</span>
      <div class="sel"><Select options={repoOptions} bind:value={st.repoLabel} /></div>
    </div>
    <div class="field">
      <span class="label">{t('ops.services')}</span>
      <div class="sel"><Select options={serviceOptions} bind:value={st.serviceLabel} /></div>
    </div>
    <Checkbox bind:checked={st.configOnly} text={t('ops.config-only')} />
    <Checkbox bind:checked={st.showHandshakes} text={t('ops.show-handshakes')} />
  {/snippet}
</FilterBar>

<style>
  .field { display: flex; align-items: center; gap: var(--sail-space-1_5); }
  .label { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .sel { min-width: 132px; display: flex; }
  .sel :global(.wrap) { flex: 1; }
</style>
