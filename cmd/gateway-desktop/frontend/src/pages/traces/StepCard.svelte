<script lang="ts">
  // renderTraceStepDrawer: the selected request's result and routing process, inline under the waterfall.
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { Button, KeyValueRow, SubtleCard } from '@mcp-gateway/ui/sail'
  import { fmtMs, resultOf, spanName, traceVerb, upstreamOf, type TraceRequest, type TraceTask } from './model'

  let { task, spanId }: { task: TraceTask; spanId: string } = $props()

  const req = $derived<TraceRequest | undefined>(task.requests.find((r) => r.trace.root.span_id === spanId))
  const res = $derived(req ? resultOf(req) : null)
  const up = $derived(req ? upstreamOf(req) : undefined)
  const callId = $derived(req?.trace.root.attributes['gen_ai.tool.call.id'])
</script>

{#if !req || !res}
  <span class="select">{t('ops.trace-select-step')}</span>
{:else}
  {@const root = req.trace.root}
  {@const ev = req.event}
  <SubtleCard>
    <div class="head">
      <span class="title">{traceVerb(ev.kind)} · {ev.title}</span>
      <span class="when">{t('ops.trace-started-at', fmtMs(root.end - root.start), fmtMs(root.start - task.start))}</span>
    </div>
    <span class="result" class:danger={res.tone === 'danger'} class:warning={res.tone === 'warning'}>{res.text}</span>
    {#each req.trace.steps.filter((x) => x.name.startsWith('routing.')) as sp (sp.span_id)}
      <KeyValueRow key={spanName(sp.name)} value={`${sp.attributes['gateway.candidates']} → ${sp.attributes['gateway.selected']} · ${fmtMs(sp.end - sp.start)}`} mono />
    {/each}
    {#if req.model}<KeyValueRow key={t('ops.routing-model')} value={req.model} mono />{/if}
    {#if req.promptTokens > 0}<KeyValueRow key={t('ops.trace-input-tokens')} value={String(req.promptTokens)} mono />{/if}
    {#if ev.service_id}<KeyValueRow key={t('ops.trace-service')} value={`${ev.service_id} · ${ev.protocol ?? ''}`.trim()} mono />{/if}
    {#if ev.decision}<KeyValueRow key={t('ops.trace-decision')} value={t('ops.decision-' + ev.decision)} />{/if}
    {#if ev.rule_id}<KeyValueRow key={t('ops.trace-rule')} value={ev.rule_id} mono />{/if}
    {#if ev.approval_id}<KeyValueRow key={t('ops.trace-approval')} value={ev.approval_id} mono />{/if}
    {#if up}<KeyValueRow key={t('ops.trace-upstream')} value={fmtMs(up.end - up.start)} mono />{/if}
    {#if callId !== undefined}<KeyValueRow key={t('ops.trace-call-id')} value={String(callId)} mono />{/if}
    <div class="act"><Button size="sm" onclick={() => route.go(`/app/logs/event/${ev.id}`)}>{t('ops.trace-open-event')}</Button></div>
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
