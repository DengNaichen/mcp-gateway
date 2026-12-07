<script lang="ts">
  import { cleanDescriptionSummary } from '../core/description.js'
  let { raw, emptyFallback = '', maxLines = 1 }: { raw: string; emptyFallback?: string; maxLines?: number } = $props()
  const summary = $derived(cleanDescriptionSummary(raw))
</script>

{#if summary}
  <span class="sum" class:one={maxLines <= 1} style:-webkit-line-clamp={maxLines > 1 ? maxLines : undefined}>{summary}</span>
{:else if emptyFallback}
  <span class="fallback">{emptyFallback}</span>
{/if}

<style>
  .sum {
    min-width: 0;
    font-size: var(--sail-text-xs);
    line-height: var(--sail-leading-normal);
    color: var(--sail-ink-muted);
    overflow: hidden;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    overflow-wrap: anywhere;
  }
  .sum.one { display: block; white-space: nowrap; text-overflow: ellipsis; }
  .fallback {
    display: block;
    font-size: var(--sail-text-xs);
    color: var(--sail-ink-faint);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
