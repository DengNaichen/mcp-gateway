<script lang="ts">
  import { openPlayground } from '../playground/state.svelte'
  import { reposStore } from '../repos/store.svelte'
  import { bindEventRepository } from '$data/events'
  import { scenario } from '$data/scenario.svelte'
  import { openServiceTool } from '../services/search'
  // renderLogsInspectorPane: header, metrics, audit meta, linked approval, repo scope, payload.
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import type { Approval, Event, Repository, Tool } from '$data/types'
  import { Badge, Button, KeyValueRow, QuietStatus } from '@mcp-gateway/ui/sail'
  import { Inspector, InspectorSection } from '@mcp-gateway/ui/views/logs'
  import { traceVerb, readTraceRequest, hasTrace } from '../traces/model'
  import PolicyEffect from './PolicyEffect.svelte'
  import {
    agentName, cliCommand, matchedBoundRepo,
    parseEventDetail, replayRepoKey, skillTrust, APPROVAL_PENDING, type ParsedScope,
  } from './parse'
  import { logsState as st } from './state.svelte'

  let { ev, toolById, repos, approvals, events }: {
    ev: Event; toolById: Map<string, Tool>; repos: Repository[]; approvals: Approval[]; events: Event[]
  } = $props()

  const parsed = $derived(parseEventDetail(ev, toolById))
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
  const go = (p: string) => route.go(p)
</script>

<Inspector entry={{ id: ev.id, title: ev.title.trim() || ev.id, kind: ev.kind, status: ev.status, verb: traceVerb(ev.kind),
  durationMs: ev.duration_ms, time: ev.time }} detail={parsed} {auditRows} bind:showRaw={st.showRaw} bind:payloadTab={st.payloadTab}
  linked={linkedSection} scope={scopeSection}>
  {#snippet actions()}
    {#if showOpenTrace && req}
      <Button size="sm" onclick={() => go(`/app/traces/${req.trace.group}/${req.trace.root.span_id}`)}>{t('ops.trace-open')}</Button>
    {/if}
    {#if ev.kind === 'discover' && ev.title.trim()}
      <Button size="sm" onclick={() => openPlayground(ev.title, replayRepoKey(repos, parsed.scope))}>{t('ops.replay-in-sandbox')}</Button>
    {/if}
    {#if ev.kind === 'invoke' && regTool}
      <Button size="sm" onclick={() => openServiceTool(regTool)}>{t('ops.view-contract')}</Button>
    {/if}
  {/snippet}
  {#snippet policy()}<PolicyEffect effect={ev.decision ?? ''} />{/snippet}
  {#snippet auditExtra()}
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
  {/snippet}
  {#snippet toolAction(id)}
    {@const knownTool = id ? toolById.get(id) : undefined}
    {#if knownTool}<Button size="sm" onclick={() => openServiceTool(knownTool)}>{t('services.search.open_tool')}</Button>{/if}
  {/snippet}
</Inspector>

{#snippet linkedSection()}
  {#if ev.approval_id}
    <InspectorSection title={t('approval.linked-title')}>
      {#snippet actions()}
        {#if linked && linked.status === APPROVAL_PENDING}
          <Button size="sm" onclick={() => (st.approvalSelected = linked.id)}>{t('approval.linked-review')}</Button>
        {/if}
      {/snippet}
      {#if !linked}
        <span class="note">{t('approval.linked-missing', ev.approval_id)}</span>
      {:else}
        {#each linkedRows as [k, v] (k)}<KeyValueRow key={k} value={v} mono />{/each}
      {/if}
    </InspectorSection>
  {/if}
{/snippet}

{#snippet scopeSection()}
  {#if parsed.scope}
    {@const sc = parsed.scope}
    {@const bound = boundRepo}
    <InspectorSection title={t('ops.repo-scope')}>
      {#snippet status()}
          {#if sc.status}
            {#if scopeErr(sc.status)}
              <Badge tone="danger" label={sc.status} />
            {:else}
              <QuietStatus label={sc.status} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-strong)" />
            {/if}
          {/if}
      {/snippet}
      {#snippet actions()}
          {#if bound}
            <Button size="sm" onclick={() => go(`/app/repos/${encodeURIComponent(bound.id)}`)}>{t('ops.repo-rule')}</Button>
          {:else if canBind(sc)}
            <Button size="sm" disabled={binding} onclick={() => bind(sc)}>{t('ops.bind-this-repo')}</Button>
          {/if}
      {/snippet}
      {#if sc.agent}<KeyValueRow key={t('ops.calling-client')} value={`${agentName(sc.agent)} (${sc.agent})`} />{/if}
      {#if scopeRepoDisplay(sc)}<KeyValueRow key={t('ops.repo-label')} value={scopeRepoDisplay(sc)} />{/if}
      {#if sc.root}<KeyValueRow key={t('ops.workdir')} value={sc.root} mono />{/if}
      {#if sc.matchedRule}<KeyValueRow key={t('ops.matched-rule')} value={sc.matchedRule} mono />{/if}
    </InspectorSection>
  {/if}
{/snippet}

<style>
  .trust { display: flex; align-items: center; width: 100%; padding: var(--sail-space-1_5) 0; gap: var(--sail-space-3); }
  .tk { width: 116px; flex-shrink: 0; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); }
  .thint { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .note { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
</style>
