<script lang="ts">
  // renderCatalogToolRow (catalog/list.go).
  import { t } from '$lib/i18n'
  import { Badge, Button, DescSummary, Toggle } from '$lib/sail'
  import type { Server, Tool } from '$lib/mock/types'

  let {
    tool, srv, hits, maxDescLines, selected, last, needsApproval, toggling, ontoggle, onselect, ontogglepanel,
  }: {
    tool: Tool
    srv: Server | undefined
    hits: number
    maxDescLines: number
    selected: boolean
    last: boolean
    needsApproval: boolean
    toggling: boolean
    ontoggle: () => void
    onselect: () => void
    ontogglepanel: () => void
  } = $props()
  const srvName = $derived(srv?.name || tool.server_id)
</script>

<div class="row" class:selected class:last>
  <button class="info" type="button" onclick={onselect}>
    <div class="head">
      <span class="name mono ellipsis">{tool.name}</span>
      <span class="srv ellipsis">{srvName}</span>
      {#if !tool.read_only}<Badge tone="warning" label={t('ops.write-access')} />{/if}
      {#if needsApproval}<Badge tone="warning" label={t('policy.needs-approval')} />{/if}
    </div>
    <DescSummary raw={tool.description} emptyFallback={t('ops.no-description')} maxLines={maxDescLines} />
  </button>
  <div class="acts">
    {#if hits > 0}<span class="hits">{t('ops.hits-count', hits)}</span>{/if}
    <Toggle checked={tool.enabled} disabled={toggling} label={t('ops.open-state-for', tool.name)} onchange={ontoggle} />
    <Button size="sm" onclick={ontogglepanel}>{selected ? t('ops.collapse') : t('ops.details')}</Button>
  </div>
</div>

<style>
  .row { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 13px 20px; gap: 14px; background: var(--sail-bg-surface); border-bottom: 1px solid var(--sail-divider); }
  .row.last { border-bottom: 0; }
  .row:hover:not(.selected) { background: var(--sail-bg-hover); }
  .row.selected { background: var(--sail-accent-soft); }
  .info { display: flex; flex-direction: column; align-items: flex-start; flex: 1 1 0; min-width: 0; gap: 4px; padding: 0; border: 0; background: transparent; text-align: left; cursor: pointer; font: inherit; }
  .head { display: flex; align-items: center; width: 100%; gap: 8px; min-width: 0; }
  .name { font-size: 13px; font-weight: 600; color: var(--sail-ink-strong); min-width: 0; flex-shrink: 1; }
  .selected .name { color: var(--sail-accent); }
  .srv { font-size: 11.5px; color: var(--sail-ink-faint); flex-shrink: 0; max-width: 40%; }
  .info > :global(*:last-child) { width: 100%; }
  .acts { display: flex; align-items: center; flex-shrink: 0; gap: 12px; }
  .hits { font-size: 12px; color: var(--sail-ink-muted); font-feature-settings: 'tnum'; white-space: nowrap; }
</style>
