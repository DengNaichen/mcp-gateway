<script lang="ts">
  import { t } from '$lib/i18n'
  import { Badge, DescSummary } from '$lib/sail'
  import { openServiceTool, type searchRegistry } from './search'

  let { results, onselect }: {
    results: ReturnType<typeof searchRegistry>['tools']
    onselect?: () => void
  } = $props()
</script>

{#each results as { tool, service, hits } (tool.id)}
  <button type="button" class="row" onclick={() => { openServiceTool(tool); onselect?.() }}>
    <span class="details">
      <span class="title"><span class="mono ellipsis">{tool.name}</span><Badge label={service} /></span>
      <DescSummary raw={tool.description} maxLines={1} />
    </span>
    {#if hits > 0}<span class="hits tnum">{t('services.tools.hits', hits)}</span>{/if}
    {#if !tool.read_only}<span class="write" class:active={tool.enabled}>{t('services.tools.write_short')}</span>{/if}
  </button>
{/each}

<style>
  .row { display: flex; width: 100%; align-items: center; gap: 12px; padding: 9px 14px; border: 0; background: transparent; text-align: left; }
  .row:not(:last-child) { border-bottom: 1px solid var(--sail-divider); }
  .row:hover { background: var(--sail-bg-hover); }
  .details { display: flex; flex-direction: column; flex: 1; min-width: 0; gap: 3px; }
  .title { display: flex; align-items: center; gap: 7px; min-width: 0; color: var(--sail-ink-strong); font-size: 13px; font-weight: 600; }
  .hits { color: var(--sail-ink-muted); font-size: 12px; }
  .write { color: var(--sail-ink-faint); font-size: 11.5px; }
  .write.active { color: var(--sail-warning-ink); }
</style>
