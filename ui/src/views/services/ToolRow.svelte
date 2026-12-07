<script lang="ts">
  import type { Snippet } from 'svelte'
  import { t } from '../../core/i18n.js'
  import { DescSummary } from '../../sail/index.js'

  let { name, description, hits = 0, edited = false, selected = false, disabled = false, first = false, onopen, actions }: {
    name: string; description: string; hits?: number; edited?: boolean; selected?: boolean; disabled?: boolean
    first?: boolean; onopen: () => void; actions?: Snippet
  } = $props()
</script>

<div class="row" class:first class:disabled-svc={disabled} class:selected={selected}>
  <button class="open" type="button" onclick={onopen}>
    <span class="identity">
      <span class="name-line">
        <span class="name mono ellipsis">{name}</span>
        {#if edited}<span class="edited-tag">{t('services.tools.edited_tag')}</span>{/if}
      </span>
      <DescSummary raw={description} emptyFallback={t('services.tools.no_description')} maxLines={1} />
    </span>
    <span class="row-meta">
      {#if hits}<span class="hits tnum">{t('services.tools.hits', hits)}</span>{/if}
      <span class="chev" aria-hidden="true">›</span>
    </span>
  </button>
  {@render actions?.()}
</div>

<style>
  .row { display: flex; align-items: center; gap: var(--sail-space-3); padding-right: var(--sail-space-4); border-top: 1px solid var(--sail-divider); contain: layout style paint; transition: background-color var(--sail-duration-hover-out) var(--sail-ease); }
  .row.first { border-top: 0; }
  .row:hover { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .row.selected { background: var(--sail-bg-hover); box-shadow: inset 2px 0 0 var(--sail-accent); }
  .row.disabled-svc { opacity: 0.55; }
  .open { display: flex; flex: 1; min-width: 0; align-items: center; justify-content: space-between; gap: var(--sail-space-3); padding: var(--sail-space-3) 0 var(--sail-space-3) var(--sail-space-4); border: 0; background: transparent; text-align: left; }
  .open:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .identity { display: flex; flex-direction: column; flex: 1; min-width: 0; gap: 2px; }
  .name-line { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; }
  .name { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .edited-tag { flex-shrink: 0; font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-accent); background: var(--sail-accent-soft); padding: 0 var(--sail-space-1_5); border-radius: var(--sail-radius-xs); line-height: 1.5; }
  .row-meta { display: inline-flex; align-items: center; gap: var(--sail-space-3); flex-shrink: 0; }
  .hits { color: var(--sail-ink-faint); font-size: var(--sail-text-xs); white-space: nowrap; }
  .chev { color: var(--sail-ink-faint); font-size: var(--sail-text-sm); opacity: 0; }
  .row:hover .chev { opacity: 1; }
</style>
