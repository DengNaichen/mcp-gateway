<script lang="ts">
  // playground_policy.go: policy simulation card.
  import { tick } from 'svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { scenario } from '$data/scenario.svelte'
  import { evaluatePolicy, policyTools } from '$data/playground'
  import type { PlaygroundState } from './state.svelte'
  import { AlertBox, Badge, Button, Card, CardTitle, QuietStatus, SearchField, Select, StatusDot } from '@mcp-gateway/ui/sail'

  let { repoOptions, repoLabelToKey, st }: { repoOptions: string[]; repoLabelToKey: Record<string, string>; st: PlaygroundState } = $props()

  const PICKER_PAGE_SIZE = 50

  const s = $derived(scenario())
  const toolOptions = $derived(policyTools(s))
  const toolSet = $derived(new Set(toolOptions))

  const policy = $derived(st.policy)
  const result = $derived(policy.result)

  // The selected tool falls back to the first option when it disappears.
  const toolId = $derived(toolSet.has(policy.tool) ? policy.tool : (toolOptions[0] ?? ''))
  const repoLabel = $derived(repoOptions.find((label) => repoLabelToKey[label] === policy.repo) ?? repoOptions[0] ?? '')

  let pickerOpen = $state(false)
  let pickerQuery = $state('')
  let pickerLimit = $state(PICKER_PAGE_SIZE)
  let pickerPop = $state<HTMLDivElement>()

  $effect(() => {
    pickerQuery
    pickerLimit = PICKER_PAGE_SIZE
  })

  const pickerQueryLower = $derived(pickerQuery.trim().toLowerCase())
  const filteredTools = $derived(
    pickerQueryLower
      ? toolOptions.filter((id) => id.toLowerCase().includes(pickerQueryLower))
      : toolOptions,
  )
  const shownTools = $derived(
    filteredTools.length > pickerLimit ? filteredTools.slice(0, pickerLimit) : filteredTools,
  )
  const remainingTools = $derived(filteredTools.length - shownTools.length)

  async function togglePicker() {
    pickerOpen = !pickerOpen
    if (pickerOpen) {
      pickerQuery = ''
      pickerLimit = PICKER_PAGE_SIZE
      await tick()
      pickerPop?.querySelector('input')?.focus()
    }
  }

  function chooseTool(v: string) {
    policy.tool = v
    policy.result = null
    pickerOpen = false
  }

  function onPickerKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      pickerOpen = false
    } else if (e.key === 'Enter' && shownTools.length > 0) {
      e.preventDefault()
      chooseTool(shownTools[0])
    }
  }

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
        <div class="picker">
          <button
            type="button"
            class="picker-btn"
            class:open={pickerOpen}
            aria-label={t('policy.sim-tool')}
            aria-haspopup="listbox"
            aria-expanded={pickerOpen}
            title={toolId}
            onclick={togglePicker}
          >
            <span class="picker-val mono ellipsis">{toolId}</span>
            <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
          </button>
          {#if pickerOpen}
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
            <div class="scrim" onclick={() => (pickerOpen = false)}></div>
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <div class="pop sail-popover-surface" bind:this={pickerPop} onkeydown={onPickerKey}>
              <div class="psearch">
                <SearchField bind:value={pickerQuery} placeholder={t('services.tools.search')} />
              </div>
              <div class="plist" role="listbox" aria-label={t('policy.sim-tool')}>
                {#if shownTools.length === 0}
                  <span class="pempty">{t('services.tools.no_match')}</span>
                {:else}
                  {#each shownTools as opt (opt)}
                    <button
                      type="button"
                      role="option"
                      class="popt mono ellipsis"
                      class:sel={opt === toolId}
                      aria-selected={opt === toolId}
                      title={opt}
                      onclick={() => chooseTool(opt)}
                    >
                      {opt}
                    </button>
                  {/each}
                  {#if remainingTools > 0}
                    <div class="pmore">
                      <Button size="sm" onclick={() => (pickerLimit += PICKER_PAGE_SIZE)}>
                        {t('ops.load-more', Math.min(PICKER_PAGE_SIZE, remainingTools))}
                      </Button>
                      <span class="pmeta tnum">{shownTools.length} / {filteredTools.length}</span>
                    </div>
                  {/if}
                {/if}
              </div>
            </div>
          {/if}
        </div>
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
    <div class="result-block">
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
    </div>
  {/if}
</Card>

<style>
  .form { display: flex; flex-wrap: wrap; align-items: center; width: 100%; gap: var(--sail-space-3); }
  .field { display: flex; align-items: center; gap: var(--sail-space-1_5); }
  .lbl { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .none { font-size: var(--sail-text-xs); color: var(--sail-ink-faint); white-space: nowrap; }
  .sel { display: inline-flex; }
  .sel :global(.wrap) { width: 100%; }
  .picker { position: relative; display: inline-flex; min-width: 220px; max-width: 340px; }
  .picker-btn {
    display: inline-flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--sail-space-2);
    width: 100%;
    height: var(--sail-control-h-md);
    padding: 0 var(--sail-space-2_5) 0 var(--sail-space-3);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    border: 1px solid var(--sail-border);
    color: var(--sail-ink-body);
    font-size: var(--sail-text-xs);
    text-align: left;
    transition:
      background-color var(--sail-duration-fast) var(--sail-ease),
      border-color var(--sail-duration-fast) var(--sail-ease),
      box-shadow var(--sail-duration-fast) var(--sail-ease);
  }
  .picker-btn:hover { background: var(--sail-bg-hover); border-color: var(--sail-border-strong); }
  .picker-btn.open, .picker-btn:focus-visible { border-color: var(--sail-accent); box-shadow: var(--sail-focus-ring-shadow); outline: none; }
  .picker-btn svg { flex-shrink: 0; color: var(--sail-ink-muted); }
  .picker-val { flex: 1 1 0; min-width: 0; }
  .scrim { position: fixed; inset: 0; z-index: calc(var(--sail-z-dropdown) - 1); }
  .pop { position: absolute; z-index: var(--sail-z-dropdown); top: calc(100% + var(--sail-space-1_5)); left: 0; width: 340px; max-width: min(340px, 80vw); display: flex; flex-direction: column; overflow: hidden; }
  .psearch { padding: var(--sail-space-2); border-bottom: 1px solid var(--sail-divider); }
  .plist { max-height: 260px; overflow-y: auto; padding: var(--sail-space-1); display: flex; flex-direction: column; gap: 1px; }
  .popt {
    width: 100%;
    padding: var(--sail-space-1_5) var(--sail-space-2);
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    color: var(--sail-ink-body);
    font-size: var(--sail-text-xs);
    text-align: left;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .popt:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .popt.sel { background: var(--sail-bg-hover); color: var(--sail-ink-strong); font-weight: var(--sail-weight-medium); box-shadow: inset 2px 0 0 var(--sail-accent); }
  .pempty { padding: var(--sail-space-4) var(--sail-space-3); text-align: center; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .pmore { display: flex; align-items: center; justify-content: center; gap: var(--sail-space-2); padding: var(--sail-space-1_5) var(--sail-space-1) 2px; border-top: 1px solid var(--sail-divider); margin-top: var(--sail-space-1); }
  .pmeta { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
  .actions { display: flex; justify-content: flex-end; width: 100%; }
  .result-block { display: flex; flex-direction: column; width: 100%; padding-top: var(--sail-space-4); gap: var(--sail-space-2); border-top: 1px solid var(--sail-divider); }
  .verdict { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; }
  .vlbl { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); white-space: nowrap; }
  .rule { font-size: var(--sail-text-xs); color: var(--sail-ink-body); user-select: text; white-space: nowrap; }
  .reason { font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--sail-ink-body); user-select: text; }
  .trace { display: flex; flex-direction: column; width: 100%; }
  .step { display: flex; align-items: center; width: 100%; padding: var(--sail-space-2) 0; gap: var(--sail-space-3); border-bottom: 1px solid var(--sail-divider); }
  .step.last { border-bottom: 0; }
  .stage { width: 120px; flex-shrink: 0; font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .detail { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
