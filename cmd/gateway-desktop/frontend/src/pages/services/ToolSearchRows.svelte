<script lang="ts">
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button, DescSummary } from '@mcp-gateway/ui/sail'
  import { openServiceTool, type searchRegistry } from './search'

  const DEFAULT_PAGE_SIZE = 50

  let { results, onselect, compact = false, pageSize = DEFAULT_PAGE_SIZE, resetKey = '' }: {
    results: ReturnType<typeof searchRegistry>['tools']
    onselect?: () => void
    compact?: boolean
    pageSize?: number
    resetKey?: string
  } = $props()

  let shownCount = $state(DEFAULT_PAGE_SIZE)
  $effect(() => {
    resetKey
    shownCount = pageSize
  })

  const visible = $derived(pageSize > 0 && results.length > shownCount ? results.slice(0, shownCount) : results)
  const remaining = $derived(results.length - visible.length)
</script>

{#each visible as { tool, service, hits } (tool.id)}
  <button type="button" class="row" class:compact onclick={() => { openServiceTool(tool); onselect?.() }}>
    <span class="details">
      <span class="title">
        <span class="mono ellipsis">{tool.name}</span>
        <span class="svc-chip">{service}</span>
      </span>
      <DescSummary raw={tool.description} maxLines={1} />
    </span>
    <span class="right">
      {#if hits > 0}<span class="hits tnum">{t('services.tools.hits', hits)}</span>{/if}
      {#if !tool.read_only}
        <span class="write" class:active={tool.enabled}>
          <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M11.5 2.5l2 2L5 13H3v-2l8.5-8.5z" /></svg>
          <span>{t('services.tools.write_short')}</span>
        </span>
      {:else if !compact}
        <span class="write-spacer" aria-hidden="true"></span>
      {/if}
      {#if !compact}<span class="chev" aria-hidden="true">›</span>{/if}
    </span>
  </button>
{/each}
{#if remaining > 0}
  <div class="more">
    <Button size="sm" onclick={() => (shownCount += pageSize)}>
      {t('ops.load-more', Math.min(pageSize, remaining))}
    </Button>
    <span class="more-meta tnum">{visible.length} / {results.length}</span>
  </div>
{/if}

<style>
  .row {
    display: flex;
    width: 100%;
    align-items: center;
    justify-content: space-between;
    gap: var(--sail-space-3);
    padding: var(--sail-space-3) var(--sail-space-4);
    border: 0;
    background: transparent;
    text-align: left;
    contain: layout style paint;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .row:not(.compact):not(:last-child) { border-bottom: 1px solid var(--sail-divider); }
  .row.compact { padding: var(--sail-space-2) var(--sail-space-3); border-radius: var(--sail-radius-sm); }
  .row:hover { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .row:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .details { display: flex; flex-direction: column; flex: 1; min-width: 0; gap: 2px; }
  .title { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; color: var(--sail-ink-strong); font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); }
  .svc-chip {
    flex-shrink: 0;
    font-size: var(--sail-text-2xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-muted);
    background: var(--sail-bg-subtle);
    border: 1px solid var(--sail-border);
    padding: 0 var(--sail-space-1_5);
    border-radius: var(--sail-radius-xs);
    line-height: 1.5;
  }
  .right { display: flex; align-items: center; gap: var(--sail-space-3); flex-shrink: 0; }
  .hits { color: var(--sail-ink-faint); font-size: var(--sail-text-xs); white-space: nowrap; }
  .write { display: inline-flex; align-items: center; justify-content: flex-end; gap: var(--sail-space-1); min-width: 34px; color: var(--sail-ink-faint); font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); }
  .write.active { color: var(--sail-warning-ink); }
  .write-spacer { display: inline-block; min-width: 34px; }
  .chev { color: var(--sail-ink-faint); font-size: var(--sail-text-sm); opacity: 0; }
  .row:hover .chev { opacity: 1; }
  .more { display: flex; align-items: center; justify-content: center; gap: var(--sail-space-3); width: 100%; padding: var(--sail-space-3) var(--sail-space-4); }
  .more-meta { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
</style>
