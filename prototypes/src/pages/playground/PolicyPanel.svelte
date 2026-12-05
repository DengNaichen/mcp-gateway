<script lang="ts">
  // playground_policy.go: policy simulation card.
  import { t } from '$lib/i18n'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { evaluatePolicy, policyTools } from '$lib/mock/playground'
  import type { PlaygroundState } from './state.svelte'
  import { AlertBox, Badge, Button, Card, CardTitle, QuietStatus, Select, StatusDot, SubtleCard } from '$lib/sail'

  let { repoOptions, repoLabelToKey, st }: { repoOptions: string[]; repoLabelToKey: Record<string, string>; st: PlaygroundState } = $props()

  const s = $derived(scenario())
  const toolOptions = $derived(policyTools(s))

  const policy = $derived(st.policy)
  const result = $derived(policy.result)

  // The selected tool falls back to the first option when it disappears.
  const toolId = $derived(toolOptions.includes(policy.tool) ? policy.tool : (toolOptions[0] ?? ''))
  const repoLabel = $derived(repoOptions.find((label) => repoLabelToKey[label] === policy.repo) ?? repoOptions[0] ?? '')

  const stageLabel = (stage: string) =>
    ['availability', 'deny', 'baseline', 'approve', 'allow'].includes(stage) ? t('policy.stage-' + stage) : stage
  const effectInk = (e?: string) =>
    e === 'deny' ? 'var(--sail-danger-ink)' : e === 'approve' ? 'var(--sail-warning-ink)' : 'var(--sail-success-ink)'

  async function run() {
    const current = policy
    if (current.evaluating || !toolId) return
    current.evaluating = true
    current.error = ''
    current.result = null
    const sc = s
    try {
      const res = await evaluatePolicy(sc, { tool_id: toolId, repo_id: repoLabelToKey[repoLabel] })
      current.result = res
    } catch (e) {
      current.error = e instanceof Error ? e.message : String(e)
    } finally {
      current.evaluating = false
    }
  }
</script>

<Card>
  <CardTitle title={t('policy.sim-title')} subtitle={t('policy.sim-subtitle')} />

  <div class="form">
    <div class="field">
      <span class="lbl">{t('policy.sim-tool')}</span>
      {#if toolOptions.length === 0}
        <span class="none">{t('policy.sim-no-tools')}</span>
      {:else}
        <span class="sel" style:min-width="200px"><Select options={toolOptions} value={toolId} onchange={(v) => { policy.tool = v; policy.result = null }} /></span>
      {/if}
    </div>
    <div class="field">
      <span class="lbl">{t('ops.repo-label')}</span>
      <span class="sel" style:min-width="156px"><Select options={repoOptions} value={repoLabel} onchange={(v) => { policy.repo = repoLabelToKey[v]; policy.result = null }} /></span>
    </div>
  </div>

  <div class="actions">
    <Button variant="primary" disabled={policy.evaluating || !toolId} onclick={run}>{policy.evaluating ? t('policy.sim-running') : t('policy.sim-run')}</Button>
  </div>

  {#if policy.error}<AlertBox tone="danger" title={t('policy.sim-failed')} detail={policy.error} />{/if}

  {#if result}
    {@const trace = result.trace ?? []}
    <SubtleCard>
      <div class="verdict">
        <span class="vlbl">{t('policy.sim-verdict')}</span>
        {#if result.effect === 'deny'}<Badge tone="danger" label="deny" />
        {:else if result.effect === 'approve'}<Badge tone="warning" label="approve" />
        {:else if result.effect === 'allow'}<QuietStatus label="allow" dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-strong)" />
        {:else if result.effect}<Badge tone="neutral" label={result.effect} />{/if}
        {#if result.rule_id}<span class="mono rule">{result.rule_id}</span>{/if}
      </div>
      {#if result.reason}<span class="reason">{result.reason}</span>{/if}

      {#if trace.length > 0}
        <div class="trace">
          {#each trace as step, i (i)}
            {@const detail = (step.matched ? step.effect + (step.rule_id ? ' · ' + step.rule_id : '') : t('policy.step-pass')) + (step.reason ? ' · ' + step.reason : '')}
            <div class="step" class:last={i === trace.length - 1}>
              <StatusDot color={step.matched ? effectInk(step.effect) : 'var(--sail-border-strong)'} />
              <span class="stage">{stageLabel(step.stage)}</span>
              <span class="detail mono" title={detail}>{detail}</span>
            </div>
          {/each}
        </div>
      {/if}
    </SubtleCard>
  {/if}
</Card>

<style>
  .form { display: flex; flex-wrap: wrap; align-items: center; width: 100%; gap: 12px; }
  .field { display: flex; align-items: center; gap: 6px; }
  .lbl { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .none { font-size: 12.5px; color: var(--sail-ink-faint); white-space: nowrap; }
  .sel { display: inline-flex; }
  .sel :global(.wrap) { width: 100%; }
  .actions { display: flex; justify-content: flex-end; width: 100%; }
  .verdict { display: flex; align-items: center; gap: 10px; min-width: 0; }
  .vlbl { font-size: 12px; font-weight: 600; color: var(--sail-ink-muted); white-space: nowrap; }
  .rule { font-size: 12px; color: var(--sail-ink-body); user-select: text; white-space: nowrap; }
  .reason { font-size: 12.5px; line-height: 1.45; color: var(--sail-ink-body); user-select: text; }
  .trace { display: flex; flex-direction: column; width: 100%; }
  .step { display: flex; align-items: center; width: 100%; padding: 8px 0; gap: 10px; border-bottom: 1px solid var(--sail-divider); }
  .step.last { border-bottom: 0; }
  .stage { width: 120px; flex-shrink: 0; font-size: 12.5px; font-weight: 500; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .detail { flex: 1 1 0; min-width: 0; font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
