<script lang="ts">
  import type { Snippet } from 'svelte'
  import { copyWithToast } from '../../core/clipboard.js'
  import { t } from '../../core/i18n.js'
  import { toast } from '../../core/toast.svelte.js'
  import { AlertBox, Badge, Button, CodeBlock, DescSummary, KeyValueRow, QuietStatus, Segmented } from '../../sail/index.js'
  import { formatDate, formatTime, isErrorStatus, statusDotColor } from './status.js'
  import type { LogEntry, LogDetail, LogJson } from './model.js'
  import InspectorSection from './InspectorSection.svelte'
  import '../../styles/sail.css'

  let { entry, detail: parsed, auditRows = [], showRaw = $bindable(false), payloadTab = $bindable(0), actions,
    policy, auditExtra, linked, scope, toolAction }: {
    entry: LogEntry; detail: LogDetail; auditRows?: [string, string][]
    showRaw?: boolean; payloadTab?: number
    actions?: Snippet; policy?: Snippet; auditExtra?: Snippet; linked?: Snippet; scope?: Snippet
    toolAction?: Snippet<[toolId: string]>
  } = $props()

  const eventJson = $derived(parsed.fullEventJson)
  const detailJson = $derived(parsed.detailJson)
  const hasPayload = $derived(eventJson !== undefined || detailJson !== undefined)

  function readJson(source: LogJson): string {
    return typeof source === 'function' ? source() : source
  }

  function copyJson() {
    if (eventJson !== undefined) return copyWithToast(readJson(eventJson), t('ops.copied-event-json'))
    if (detailJson !== undefined) return copyWithToast(readJson(detailJson), t('ops.copied-detail-payload'))
  }

  const hasExtraMeta = $derived(Boolean(parsed.model || parsed.eligible !== undefined || parsed.servers.length || parsed.client || parsed.method || parsed.fields.length))
  const tokMain = $derived(parsed.promptTokens !== undefined || parsed.outputTokens !== undefined
    ? `${(parsed.promptTokens ?? 0) + (parsed.outputTokens ?? 0)} tok` : '—')
  const tokSub = $derived(parsed.promptTokens !== undefined || parsed.outputTokens !== undefined
    ? `${parsed.promptTokens ?? 0} in · ${parsed.outputTokens ?? 0} out` : '')
</script>

<div class="inspector sail-elev-card">
  <div class="head">
    <div class="hl">
      <div class="meta">
        {#if isErrorStatus(entry.status)}
          <Badge tone="danger" dot label={entry.status} />
        {:else if entry.status === 'needs_context'}
          <Badge tone="warning" dot label={entry.status} />
        {:else}
          <QuietStatus label={entry.status} dotColor={statusDotColor(entry.status)} textColor="var(--sail-ink-strong)" />
        {/if}
        <span class="verb">{entry.verb}</span>
        <span class="id mono">{entry.id}</span>
      </div>
      <span class="title" class:mono={entry.kind === 'invoke'}>{entry.title}</span>
    </div>
    {#if actions || hasPayload}
      <div class="actions">
        {@render actions?.()}
        {#if hasPayload}<Button size="sm" onclick={copyJson}>{t('ops.copy-json')}</Button>{/if}
      </div>
    {/if}
  </div>

  <div class="metrics">
    {@render tile(t('ops.duration'), `${entry.durationMs} ms`, '', true)}
    {@render tile('Token', tokMain, tokSub, true)}
    {@render tile(t('ops.time'), formatTime(entry.time), formatDate(entry.time), true)}
  </div>

  {#if auditRows.length}
    <InspectorSection title={t('policy.audit-meta')} actions={policy}>
      {#each auditRows as [k, v] (k)}<KeyValueRow key={k} value={v} mono />{/each}
      {@render auditExtra?.()}
    </InspectorSection>
  {/if}

  {@render linked?.()}

  {#if hasExtraMeta}
    <InspectorSection>
      {#if parsed.model}<KeyValueRow key={t('ops.routing-model')} value={parsed.model} mono />{/if}
      {#if parsed.eligible !== undefined}<KeyValueRow key={t('ops.candidate-narrowing')} value={`${parsed.eligible} → ${parsed.tools.length}`} mono />{/if}
      {#if parsed.servers.length}<KeyValueRow key={t('ops.matched-services')} value={parsed.servers.join(', ')} mono />{/if}
      {#if parsed.method}<KeyValueRow key={t('ops.protocol-method')} value={parsed.method} mono />{/if}
      {#if parsed.agentToolName}<KeyValueRow key={t('ops.meta-tool')} value={parsed.agentToolName} mono />{/if}
      {#if parsed.client}<KeyValueRow key={t('ops.client-label')} value={parsed.client} mono />{/if}
      {#if parsed.fields.length}<KeyValueRow key={t('ops.trimmed-fields')} value={parsed.fields.join(', ')} mono />{/if}
    </InspectorSection>
  {/if}

  {@render scope?.()}

  {#if parsed.summary}
    <InspectorSection><span class="summary">{parsed.summary}</span></InspectorSection>
  {/if}
  {#if parsed.question}<AlertBox tone="warning" title={t('ops.needs-context')} detail={parsed.question} />{/if}
  {#if parsed.error}<AlertBox tone="danger" title={t('ops.execution-error')} detail={parsed.error} />{/if}

  {#if parsed.tools.length}
    <InspectorSection title={t('ops.matched-tools-count', parsed.tools.length)}>
      <div class="hits">
        {#each parsed.tools as mt, i (i)}
          <div class="hit" class:last={i === parsed.tools.length - 1}>
            <div class="hr">
              <div class="hn">
                <span class="hid mono">{mt.id || mt.name}</span>
                {#if mt.hasReadOnly && !mt.readOnly}<Badge tone="warning" label={t('ops.write-access')} />{/if}
              </div>
              {@render toolAction?.(mt.id)}
            </div>
            {#if mt.reason}
              <span class="reason">{mt.reason}</span>
            {:else if mt.description}
              <DescSummary raw={mt.description} maxLines={2} />
            {/if}
          </div>
        {/each}
      </div>
    </InspectorSection>
  {:else if entry.kind === 'discover' && !parsed.error}
    <InspectorSection><span class="nocand">{t('ops.no-candidate-tools')}</span></InspectorSection>
  {/if}

  {#if hasPayload}
    <div class="rawbtn"><Button size="sm" onclick={() => (showRaw = !showRaw)}>{showRaw ? t('ops.raw-hide') : t('ops.raw-show')}</Button></div>
    {#if showRaw}
      <div class="raw">
        {#if eventJson !== undefined && detailJson !== undefined}
          <div><Segmented options={[t('ops.raw-event-json'), t('ops.detail-payload')]} bind:value={payloadTab} /></div>
        {/if}
        {#if detailJson !== undefined && (eventJson === undefined || payloadTab === 1)}
          <CodeBlock title="DETAIL PAYLOAD" code={readJson(detailJson)} onCopied={() => toast(t('ops.copied-detail-payload'))} />
        {:else if eventJson !== undefined}
          <CodeBlock title="EVENT TRACE" code={readJson(eventJson)} onCopied={() => toast(t('ops.copied-full-event-json'))} />
        {/if}
      </div>
    {/if}
  {/if}
</div>

{#snippet tile(label: string, value: string, sub: string, mono: boolean)}
  <div class="tile">
    <span class="tl">{label}</span>
    <span class="tv tnum" class:mono>{value}</span>
    {#if sub}<span class="ts tnum">{sub}</span>{/if}
  </div>
{/snippet}

<style>
  .inspector { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; padding: var(--sail-space-5); gap: var(--sail-space-4); border-radius: var(--sail-radius-lg); background: var(--sail-bg-surface); }
  .head { display: flex; align-items: flex-start; justify-content: space-between; width: 100%; gap: var(--sail-space-3); }
  .hl { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1_5); }
  .meta { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sail-space-2); }
  .verb { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .id { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); user-select: text; white-space: nowrap; }
  .title { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .title.mono { font-size: var(--sail-text-md); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; flex-shrink: 0; gap: var(--sail-space-2); }
  .metrics { display: flex; flex-wrap: wrap; width: 100%; gap: var(--sail-space-3); }
  .tile {
    display: flex;
    flex-direction: column;
    flex: 1 1 0;
    min-width: 136px;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-1);
    border-radius: var(--sail-radius-md);
    background: var(--sail-bg-subtle);
    border: 1px solid var(--sail-divider);
  }
  .tl { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); white-space: nowrap; }
  .tv { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); white-space: nowrap; }
  .ts { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; }
  .summary { font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .nocand { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .hits { display: flex; flex-direction: column; width: 100%; }
  .hit { display: flex; flex-direction: column; width: 100%; padding: var(--sail-space-2) 0; gap: var(--sail-space-1); border-bottom: 1px solid var(--sail-divider); }
  .hit.last { border-bottom: 0; }
  .hr { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .hn { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sail-space-2); min-width: 0; }
  .hid { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .reason { font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); user-select: text; overflow-wrap: anywhere; }
  .rawbtn { display: flex; padding-top: var(--sail-space-2); border-top: 1px solid var(--sail-divider); }
  .raw { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-3); }
</style>
