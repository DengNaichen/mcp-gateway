<script lang="ts">
  import { t } from '$lib/i18n'
  import { Button, DescSummary } from '$lib/sail'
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
  .row { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 12px; padding: 11px 16px; border: 0; background: transparent; text-align: left; transition: background 0.1s ease; }
  .row:not(.compact):not(:last-child) { border-bottom: 1px solid var(--sail-divider); }
  .row.compact { padding: 8px 10px; border-radius: 7px; }
  .row:hover { background: var(--sail-bg-hover); }
  .details { display: flex; flex-direction: column; flex: 1; min-width: 0; gap: 3px; }
  .title { display: flex; align-items: center; gap: 7px; min-width: 0; color: var(--sail-ink-strong); font-size: 13px; font-weight: 600; }
  .svc-chip { flex-shrink: 0; font-size: 11.5px; font-weight: 500; color: var(--sail-ink-muted); background: var(--sail-bg-subtle); border: 1px solid var(--sail-border); padding: 0 6px; border-radius: 4px; line-height: 1.5; }
  .right { display: flex; align-items: center; gap: 12px; flex-shrink: 0; }
  .hits { color: var(--sail-ink-faint); font-size: 12px; white-space: nowrap; }
  .write { display: inline-flex; align-items: center; justify-content: flex-end; gap: 4px; min-width: 34px; color: var(--sail-ink-faint); font-size: 11.5px; font-weight: 500; }
  .write.active { color: var(--sail-warning-ink); }
  .write-spacer { display: inline-block; min-width: 34px; }
  .chev { color: var(--sail-ink-faint); font-size: 13px; opacity: 0; transition: opacity 0.1s ease; }
  .row:hover .chev { opacity: 1; }
  .more { display: flex; align-items: center; justify-content: center; gap: 10px; width: 100%; padding: 10px 16px; }
  .more-meta { font-size: 11.5px; color: var(--sail-ink-faint); }
</style>
