<script lang="ts">
  import { openPlayground } from '../playground/state.svelte'
  import { reposStore } from '../repos/store.svelte'
  import { bindEventRepository } from '$data/events'
  import { scenario } from '$data/scenario.svelte'
  import { openServiceTool } from '../services/search'
  // renderLogsInspectorPane: header, metrics, audit meta, linked approval, repo scope, payload.
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import type { Approval, Event, Repository, Tool } from '$data/types'
  import { AlertBox, Badge, Button, CodeBlock, DescSummary, KeyValueRow, QuietStatus, Segmented } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { traceVerb, readTraceRequest, hasTrace } from '../traces/model'
  import PolicyEffect from './PolicyEffect.svelte'
  import {
    agentName, cliCommand, formatDate, formatTime, hasAuditMeta, isErrorStatus, matchedBoundRepo,
    parseEventDetail, replayRepoKey, skillTrust, statusDotColor, APPROVAL_PENDING, type ParsedScope,
  } from './parse'
  import { logsState as st } from './state.svelte'

  let { ev, toolById, repos, approvals, events }: {
    ev: Event; toolById: Map<string, Tool>; repos: Repository[]; approvals: Approval[]; events: Event[]
  } = $props()

  const parsed = $derived(parseEventDetail(ev, toolById))
  const title = $derived(ev.title.trim() || ev.id)
  const req = $derived(readTraceRequest(ev))
  const showOpenTrace = $derived(req !== null && hasTrace(events, req.trace.group, req.trace.root.span_id))
  const linked = $derived(ev.approval_id ? approvals.find((a) => a.id === ev.approval_id) : undefined)
  const trust = $derived(skillTrust(ev))
  const targetToolId = $derived(parsed.toolId || ev.title)
  const regTool = $derived(toolById.get(targetToolId))
  const boundRepo = $derived(parsed.scope ? matchedBoundRepo(repos, parsed.scope) : null)

  const auditRows = $derived([
    ['protocol', ev.protocol], ['decision', ev.decision], ['rule_id', ev.rule_id], ['service_id', ev.service_id],
    ['action', ev.action], [t('policy.audit-cli-command'), cliCommand(ev)], ['approval_id', ev.approval_id], ['skill_id', ev.skill_id],
  ].filter(([, v]) => v) as [string, string][])
  const linkedRows = $derived(linked
    ? ([['status', linked.status], ['decided_by', linked.decided_by], ['decided_at', linked.decided_at], ['decision_note', linked.decision_note],
        ['expires_at', linked.expires_at], ['consumed_at', linked.consumed_at]].filter(([, v]) => v) as [string, string][])
    : [])

  const hasExtraMeta = $derived(Boolean(parsed.model || parsed.eligible !== undefined || parsed.servers.length || parsed.client || parsed.method || parsed.fields.length))
  const tokMain = $derived(parsed.promptTokens !== undefined || parsed.outputTokens !== undefined
    ? `${(parsed.promptTokens ?? 0) + (parsed.outputTokens ?? 0)} tok` : '—')
  const tokSub = $derived(parsed.promptTokens !== undefined || parsed.outputTokens !== undefined
    ? `${parsed.promptTokens ?? 0} in · ${parsed.outputTokens ?? 0} out` : '')

  const scopeErr = (s: string) => ['scope_required', 'scope_invalid', 'ambiguous_workspace', 'denied', 'error'].includes(s)
  const canBind = (sc: ParsedScope) => !boundRepo && (sc.repoId === '' || sc.repoId === '*') && (sc.root !== '' || sc.gitCommonDir !== '')
  const base = (p: string) => p.replace(/\/+$/, '').split('/').pop() ?? p

  function scopeRepoDisplay(sc: ParsedScope): string {
    let d = sc.repoName
    if (boundRepo?.name) d = boundRepo.name
    if (!d && sc.root) d = base(sc.root)
    if (d && !boundRepo && (sc.repoId === '' || sc.repoId === '*')) d += t('ops.unbound-suffix')
    return d
  }

  let binding = $state(false)
  async function bind(sc: ParsedScope) {
    if (binding) return
    binding = true
    try {
      const saved = await bindEventRepository(ev.id, sc)
      const store = reposStore(scenario())
      store.scopes.repositories = [...store.repositories.filter(r => r.id !== saved.id), saved]
      toast(t('ops.repo-bound-toast', saved.name))
    } catch (error) { toast(String(error), 'danger') }
    finally { binding = false }
  }
  function copyJson() {
    void copyWithToast(parsed.fullEventJson, t('ops.copied-event-json'))
  }
  const go = (p: string) => route.go(p)
</script>

<div class="inspector sail-elev-card">
  <div class="head">
    <div class="hl">
      <div class="meta">
        {#if isErrorStatus(ev.status)}
          <Badge tone="danger" dot label={ev.status} />
        {:else if ev.status === 'needs_context'}
          <Badge tone="warning" dot label={ev.status} />
        {:else}
          <QuietStatus label={ev.status} dotColor={statusDotColor(ev.status)} textColor="var(--sail-ink-strong)" />
        {/if}
        <span class="verb">{traceVerb(ev.kind)}</span>
        <span class="id mono">{ev.id}</span>
      </div>
      <span class="title" class:mono={ev.kind === 'invoke'}>{title}</span>
    </div>
    <div class="actions">
      {#if showOpenTrace && req}
        <Button size="sm" onclick={() => go(`/app/traces/${req.trace.group}/${req.trace.root.span_id}`)}>{t('ops.trace-open')}</Button>
      {/if}
      {#if ev.kind === 'discover' && ev.title.trim()}
        <Button size="sm" onclick={() => openPlayground(ev.title, replayRepoKey(repos, parsed.scope))}>{t('ops.replay-in-sandbox')}</Button>
      {/if}
      {#if ev.kind === 'invoke' && regTool}
        <Button size="sm" onclick={() => openServiceTool(regTool)}>{t('ops.view-contract')}</Button>
      {/if}
      <Button size="sm" onclick={copyJson}>{t('ops.copy-json')}</Button>
    </div>
  </div>

  <div class="metrics">
    {@render tile(t('ops.duration'), `${ev.duration_ms} ms`, '', true)}
    {@render tile('Token', tokMain, tokSub, true)}
    {@render tile(t('ops.time'), formatTime(ev.time), formatDate(ev.time), true)}
  </div>

  {#if hasAuditMeta(ev)}
    <div class="section">
      <div class="arow">
        <span class="sub">{t('policy.audit-meta')}</span>
        <PolicyEffect effect={ev.decision ?? ''} />
      </div>
      {#each auditRows as [k, v] (k)}<KeyValueRow key={k} value={v} mono />{/each}
      {#if trust}
        <div class="trust">
          <span class="tk">skill_trust</span>
          {#if trust === 'hook-verified'}
            <QuietStatus label={trust} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-muted)" />
          {:else}
            <Badge tone="neutral" label={trust} />
          {/if}
          {#if trust === 'declared'}<span class="thint">{t('skills.trust-declared-hint')}</span>{/if}
        </div>
      {/if}
    </div>
  {/if}

  {#if ev.approval_id}
    <div class="section">
      <div class="arow">
        <span class="sub">{t('approval.linked-title')}</span>
        {#if linked && linked.status === APPROVAL_PENDING}
          <Button size="sm" onclick={() => (st.approvalSelected = linked.id)}>{t('approval.linked-review')}</Button>
        {/if}
      </div>
      {#if !linked}
        <span class="note">{t('approval.linked-missing', ev.approval_id)}</span>
      {:else}
        {#each linkedRows as [k, v] (k)}<KeyValueRow key={k} value={v} mono />{/each}
      {/if}
    </div>
  {/if}

  {#if hasExtraMeta}
    <div class="section">
      {#if parsed.model}<KeyValueRow key={t('ops.routing-model')} value={parsed.model} mono />{/if}
      {#if parsed.eligible !== undefined}<KeyValueRow key={t('ops.candidate-narrowing')} value={`${parsed.eligible} → ${parsed.tools.length}`} mono />{/if}
      {#if parsed.servers.length}<KeyValueRow key={t('ops.matched-services')} value={parsed.servers.join(', ')} mono />{/if}
      {#if parsed.method}<KeyValueRow key={t('ops.protocol-method')} value={parsed.method} mono />{/if}
      {#if parsed.agentToolName}<KeyValueRow key={t('ops.meta-tool')} value={parsed.agentToolName} mono />{/if}
      {#if parsed.client}<KeyValueRow key={t('ops.client-label')} value={parsed.client} mono />{/if}
      {#if parsed.fields.length}<KeyValueRow key={t('ops.trimmed-fields')} value={parsed.fields.join(', ')} mono />{/if}
    </div>
  {/if}

  {#if parsed.scope}
    {@const sc = parsed.scope}
    {@const bound = boundRepo}
    <div class="section">
      <div class="arow">
        <div class="al">
          <span class="sub">{t('ops.repo-scope')}</span>
          {#if sc.status}
            {#if scopeErr(sc.status)}
              <Badge tone="danger" label={sc.status} />
            {:else}
              <QuietStatus label={sc.status} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-strong)" />
            {/if}
          {/if}
        </div>
        <div class="ar">
          {#if bound}
            <Button size="sm" onclick={() => go(`/app/repos/${encodeURIComponent(bound.id)}`)}>{t('ops.repo-rule')}</Button>
          {:else if canBind(sc)}
            <Button size="sm" disabled={binding} onclick={() => bind(sc)}>{t('ops.bind-this-repo')}</Button>
          {/if}
        </div>
      </div>
      {#if sc.agent}<KeyValueRow key={t('ops.calling-client')} value={`${agentName(sc.agent)} (${sc.agent})`} />{/if}
      {#if scopeRepoDisplay(sc)}<KeyValueRow key={t('ops.repo-label')} value={scopeRepoDisplay(sc)} />{/if}
      {#if sc.root}<KeyValueRow key={t('ops.workdir')} value={sc.root} mono />{/if}
      {#if sc.matchedRule}<KeyValueRow key={t('ops.matched-rule')} value={sc.matchedRule} mono />{/if}
    </div>
  {/if}

  {#if parsed.summary}
    <div class="section"><span class="summary">{parsed.summary}</span></div>
  {/if}
  {#if parsed.question}<AlertBox tone="warning" title={t('ops.needs-context')} detail={parsed.question} />{/if}
  {#if parsed.error}<AlertBox tone="danger" title={t('ops.execution-error')} detail={parsed.error} />{/if}

  {#if parsed.tools.length}
    <div class="section">
      <span class="sub">{t('ops.matched-tools-count', parsed.tools.length)}</span>
      <div class="hits">
        {#each parsed.tools as mt, i (i)}
          {@const knownTool = mt.id ? toolById.get(mt.id) : undefined}
          <div class="hit" class:last={i === parsed.tools.length - 1}>
            <div class="hr">
              <div class="hn">
                <span class="hid mono">{mt.id || mt.name}</span>
                {#if mt.hasReadOnly && !mt.readOnly}<Badge tone="warning" label={t('ops.write-access')} />{/if}
              </div>
              {#if knownTool}
                <Button size="sm" onclick={() => openServiceTool(knownTool)}>{t('services.search.open_tool')}</Button>
              {/if}
            </div>
            {#if mt.reason}
              <span class="reason">{mt.reason}</span>
            {:else if mt.description}
              <DescSummary raw={mt.description} maxLines={2} />
            {/if}
          </div>
        {/each}
      </div>
    </div>
  {:else if ev.kind === 'discover' && !parsed.error}
    <div class="section"><span class="nocand">{t('ops.no-candidate-tools')}</span></div>
  {/if}

  <div class="rawbtn"><Button size="sm" onclick={() => (st.showRaw = !st.showRaw)}>{st.showRaw ? t('ops.raw-hide') : t('ops.raw-show')}</Button></div>
  {#if st.showRaw}
    <div class="raw">
      <div><Segmented options={[t('ops.raw-event-json'), t('ops.detail-payload')]} bind:value={st.payloadTab} /></div>
      {#if st.payloadTab === 1}
        <CodeBlock title="DETAIL PAYLOAD" code={parsed.detailJson} onCopied={() => toast(t('ops.copied-detail-payload'))} />
      {:else}
        <CodeBlock title="EVENT TRACE" code={parsed.fullEventJson} onCopied={() => toast(t('ops.copied-full-event-json'))} />
      {/if}
    </div>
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
  .section { display: flex; flex-direction: column; width: 100%; padding-top: var(--sail-space-4); gap: var(--sail-space-1_5); border-top: 1px solid var(--sail-divider); }
  .sub { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); white-space: nowrap; }
  .arow { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .al { display: flex; align-items: center; gap: var(--sail-space-2); }
  .ar { display: flex; align-items: center; gap: var(--sail-space-1_5); }
  .trust { display: flex; align-items: center; width: 100%; padding: var(--sail-space-1_5) 0; gap: var(--sail-space-3); }
  .tk { width: 116px; flex-shrink: 0; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); }
  .thint { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .note { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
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
