<script lang="ts">
  import type { Snippet } from 'svelte'
  import { t } from '../../core/i18n.js'
  import { KeyValueRow, SubtleCard } from '../../sail/index.js'
  import { fmtMs, type StepDetail } from './waterfall.js'

  let { step, actions }: { step?: StepDetail; actions?: Snippet } = $props()
</script>

{#if !step}
  <span class="select">{t('ops.trace-select-step')}</span>
{:else}
  <SubtleCard>
    <div class="head">
      <span class="title">{step.title}</span>
      <span class="when">{t('ops.trace-started-at', fmtMs(step.duration), fmtMs(step.offset))}</span>
    </div>
    <span class="result" class:danger={step.result.tone === 'danger'} class:warning={step.result.tone === 'warning'}>{step.result.text}</span>
    {#each step.fields as field}
      <KeyValueRow key={field.label} value={field.value} mono={field.mono} />
    {/each}
    {#if actions}<div class="act">{@render actions()}</div>{/if}
  </SubtleCard>
{/if}

<style>
  .select { font-size: var(--sail-text-xs); color: var(--sail-ink-faint); }
  .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .title { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-sm); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .when { flex-shrink: 0; font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .result { font-size: var(--sail-text-xs); color: var(--sail-ink-body); user-select: text; overflow-wrap: anywhere; }
  .result.danger { color: var(--sail-danger-ink); }
  .result.warning { color: var(--sail-warning-ink); }
  .act { display: flex; }
</style>
