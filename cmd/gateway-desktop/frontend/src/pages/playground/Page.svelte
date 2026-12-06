<script lang="ts">
  // cmd/gateway-desktop/internal/playground/playground.go
  import { untrack } from 'svelte'
  import { playgroundState, replay } from './state.svelte'
  import { toast } from '$lib/toast.svelte'
  import type { PageProps } from '../index'
  import { t } from '$lib/i18n'
  import { scenario } from '$data/scenario.svelte'
  import { servers } from '$data/services'
  import { discover, eligibleTools, initialArgsForTool, invoke } from '$data/playground'
  import { reposStore } from '../repos/store.svelte'
  import type { Schemas } from '$data/types'
  import {
    AlertBox, Badge, Button, Card, CardTitle, CodeBlock, DescriptionDetail, DescSummary, EmptyState,
    FlushCard, ListCardHeader, QuietStatus, SectionHeader, Segmented, Select,
    Spinner,
} from '$lib/sail'
  import PolicyPanel from './PolicyPanel.svelte'

  let {}: PageProps = $props()

  type Selection = Schemas['Selection']
  const s = $derived(scenario())
  const pretty = (v: unknown) => JSON.stringify(v, null, 2)

  const st = $derived.by(() => {
    const sc = s
    return untrack(() => playgroundState(sc))
  })

  $effect(() => {
    const pending = replay.pending
    if (!pending) return
    replay.pending = null
    if (pending.intent) st.intent = pending.intent
    st.includeDemo = false
    st.serviceId = ''
    st.repoKey = pending.repoKey
    clearSelection()
    st.routeError = ''
    st.invokeError = ''
  })

  // ---- view model (buildPlaygroundViewModel)
  const allLabel = $derived(t('ops.all-enabled-services'))
  const scopeOptions = $derived.by(() => {
    const out = [{ label: allLabel, id: '' }]
    for (const srv of servers(s)) {
      if (!srv.enabled || (srv.demo && !st.includeDemo)) continue
      out.push({ label: `${srv.name} (${srv.id})${srv.demo ? t('ops.demo-suffix') : ''}`, id: srv.id })
    }
    return out
  })
  const selectedServiceId = $derived(scopeOptions.some((o) => o.id === st.serviceId) ? st.serviceId : '')

  const repoOptions = $derived.by(() => {
    const out: { label: string; key: string }[] = [
      { label: t('ops.admin-all'), key: '' },
      { label: t('ops.unbound-new-repo'), key: '*' },
    ]
    for (const r of reposStore(s).repositories) {
      let label = r.name || r.id
      if (r.name && out.some((o) => o.label === label)) label = `${r.name} (${r.id})`
      out.push({ label, key: r.id })
    }
    return out
  })
  const simRepoKey = $derived(repoOptions.some((o) => o.key === st.repoKey) ? st.repoKey : '')
  const repoLabelToKey = $derived(Object.fromEntries(repoOptions.map((o) => [o.label, o.key])))
  const eligibleCount = $derived(eligibleTools(s, { serviceId: selectedServiceId, repoKey: simRepoKey, includeDemo: st.includeDemo }).length)
  const serverName = (id: string) => servers(s).find((x) => x.id === id)?.name || id

  const demoExamples = $derived([
    { short: t('ops.sample-short-errors'), intent: t('ops.sample-intent-errors') },
    { short: t('ops.sample-short-ownership'), intent: t('ops.sample-intent-ownership') },
    { short: t('ops.sample-short-deploys'), intent: t('ops.sample-intent-deploys') },
  ])

  function clearSelection() {
    st.result = null
    st.selected = null
    st.invocation = null
  }

  function selectTool(sel: Selection, st = playgroundState(s)) {
    st.selected = sel
    st.tab = 0
    st.argsText = initialArgsForTool(sel)
    st.fieldsText = ''
    st.invokeError = ''
    st.invocation = null
  }

  function useExample(ex: { intent: string }) {
    st.intent = ex.intent
    st.includeDemo = true
    st.serviceId = ''
    st.repoKey = ''
    clearSelection()
    st.routeError = ''
    st.invokeError = ''
  }

  async function runDiscover() {
    const current = st
    if (!current.intent.trim() || current.routing) return
    const sc = s
    const selectedRepo = simRepoKey
    const selectedService = selectedServiceId
    const includeDemo = current.includeDemo
    current.routing = true
    current.routeError = ''
    clearSelection()
    current.invokeError = ''
    try {
      const res = await discover(sc, {
        intent: current.intent, context: current.context, include_demo: current.includeDemo,
        services: selectedServiceId ? [selectedServiceId] : undefined,
        sim_scope: { repo_key: simRepoKey },
      })
      if (selectedRepo !== simRepoKey || selectedService !== selectedServiceId || includeDemo !== current.includeDemo) return
      current.result = res
      if (res.tools && res.tools.length > 0) selectTool(res.tools[0], current)
    } catch (e) {
      current.routeError = e instanceof Error ? e.message : String(e)
    } finally {
      current.routing = false
    }
  }

  async function runInvoke() {
    const current = st
    if (current.invoking || !current.selected || simRepoKey) return
    let parsed: Record<string, never>
    try {
      parsed = JSON.parse(current.argsText.trim() || '{}')
      if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('Expected a JSON object')
    } catch (e) {
      current.invokeError = t('ops.invalid-json-arguments', e instanceof Error ? e.message : String(e))
      return
    }
    const fields = current.fieldsText.split(',').map((x) => x.trim()).filter(Boolean)
    current.invoking = true
    current.invokeError = ''
    current.invocation = null
    try {
      current.invocation = await invoke(s, { tool_id: current.selected.id, arguments: parsed, fields })
    } catch (e) {
      current.invokeError = e instanceof Error ? e.message : String(e)
    } finally {
      current.invoking = false
    }
  }

  function onIntentKey(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault()
      void runDiscover()
    }
  }

  const statusLabel = (st: string) =>
    st === 'selected' ? t('ops.routing-matched') : st === 'needs_context' ? t('ops.routing-needs-more') : st === 'no_match' ? t('ops.no-match') : st
  const headerNote = $derived(
    st.result
      ? t('ops.candidates-with-latency', st.result.eligible, st.result.duration_ms) +
        (st.result.prompt_tokens + st.result.output_tokens > 0 ? ` · ${st.result.prompt_tokens + st.result.output_tokens} tok` : '')
      : '',
  )
</script>

<SectionHeader title={t('ops.playground')}>
  {#snippet right()}<span class="count tnum">{t('ops.candidates', eligibleCount)}</span>{/snippet}
</SectionHeader>

<div class="cols">
  <div class="col">
    <!-- Composer -->
    <Card>
      <CardTitle title={t('ops.task-intent')}>
        {#snippet right()}<span class="mono kbd">⌘+Enter</span>{/snippet}
      </CardTitle>

      <textarea class="ta" rows="3" placeholder={t('ops.task-intent-placeholder')} bind:value={st.intent} onkeydown={onIntentKey}></textarea>

      {#if st.showContext}
        <div class="ctx">
          <span class="ctx-lbl">{t('ops.extra-context')}</span>
          <textarea class="ta" rows="2" placeholder={t('ops.extra-context-placeholder')} bind:value={st.context}></textarea>
        </div>
      {/if}

      <div class="demo-row">
        <Button size="sm" onclick={() => (st.showContext = !st.showContext)}>{st.showContext ? t('ops.context-close') : t('ops.context-open')}</Button>
        <div class="demo-btns">
          {#each demoExamples as ex, i (i)}
            <Button size="sm" onclick={() => useExample(ex)}>{ex.short}</Button>
          {/each}
        </div>
      </div>

      <div class="rule"></div>

      <div class="selectors">
        <div class="field">
          <span class="lbl">{t('ops.services')}</span>
          <span class="sel" style:min-width="164px">
            <Select options={scopeOptions.map((o) => ({ value: o.id, label: o.label }))} value={selectedServiceId} label={t('ops.services')} onchange={(v) => { st.serviceId = v; clearSelection() }} />
          </span>
        </div>
        <div class="field">
          <span class="lbl">{t('ops.repo-label')}</span>
          <span class="sel" style:min-width="156px">
            <Select options={repoOptions.map((o) => ({ value: o.key, label: o.label }))} value={simRepoKey} label={t('ops.repo-label')} onchange={(v) => { st.repoKey = v; clearSelection() }} />
          </span>
        </div>
      </div>

      <div class="footer">
        <label class="check">
          <input type="checkbox" bind:checked={st.includeDemo} onchange={clearSelection} />
          <span>{t('ops.demo-tools')}</span>
        </label>
        <Button variant="primary" disabled={!st.intent.trim() || st.routing} onclick={runDiscover}>
          {st.routing ? t('ops.routing-in-progress') : t('ops.start-routing')}
        </Button>
      </div>
    </Card>

    <!-- Results -->
    <FlushCard>
      <ListCardHeader title={t('ops.routing-result')} note={headerNote}>
        {#snippet right()}
          {#if st.result}
            {#if st.result.status === 'selected'}
              <QuietStatus label={t('ops.routing-matched')} dotColor="var(--sail-success-dot)" textColor="var(--sail-ink-strong)" />
            {:else if st.result.status === 'needs_context'}
              <Badge tone="warning" label={t('ops.routing-needs-more')} />
            {:else if st.result.status === 'error' || st.result.status === 'failed'}
              <Badge tone="danger" label={statusLabel(st.result.status)} />
            {:else}
              <QuietStatus label={statusLabel(st.result.status)} dotColor="var(--sail-ink-faint)" textColor="var(--sail-ink-muted)" />
            {/if}
          {/if}
        {/snippet}
      </ListCardHeader>

      {#if st.routeError}
        <div class="pad-alert"><AlertBox tone="danger" title={t('ops.routing-failed')} detail={st.routeError} /></div>
      {/if}

      {#if st.routing}
        <div class="busy">
          <span class="spin-row"><Spinner /><span class="spin-lbl">{t('ops.discovering-tools')}</span></span>
          <span class="busy-sub">{t('ops.evaluating-candidates')}</span>
        </div>
      {:else if !st.result}
        {#if !st.routeError}
          <div class="pad20"><EmptyState title={t('ops.no-routing-yet')} /></div>
        {/if}
      {:else}
        {#if st.result.summary || st.result.question}
          <div class="banner">
            {#if st.result.summary}<span class="sum">{st.result.summary}</span>{/if}
            {#if st.result.question}<span class="follow">{t('ops.suggested-followup', st.result.question)}</span>{/if}
          </div>
        {/if}
        {#if !st.result.tools || st.result.tools.length === 0}
          <div class="pad20"><EmptyState title={t('ops.no-tool-matched')} /></div>
        {:else}
          {#each st.result.tools as sel, idx (sel.id)}
            {@const on = st.selected?.id === sel.id}
            <button class="hit" class:on class:last={idx === st.result.tools.length - 1} type="button" onclick={() => selectTool(sel)}>
              <span class="hit-main">
                <span class="hit-head">
                  <span class="mono idx">#{idx + 1}</span>
                  <span class="mono hit-name" class:on>{sel.name}</span>
                  <span class="hit-srv">{serverName(sel.server_id)}</span>
                </span>
                {#if sel.reason}
                  <span class="hit-reason">{sel.reason}</span>
                {:else}
                  <DescSummary raw={sel.description} />
                {/if}
              </span>
              {#if !sel.read_only}<span class="noshrink"><Badge tone="warning" label={t('ops.write-access')} /></span>{/if}
            </button>
          {/each}
        {/if}
      {/if}
    </FlushCard>

    <PolicyPanel repoOptions={repoOptions.map((o) => o.label)} {repoLabelToKey} {st} />
  </div>

  <div class="col">
    <!-- Inspector -->
    <Card>
      <CardTitle title={t('ops.tool-inspector')}>
        {#snippet right()}
          {#if st.selected}
            {#if st.selected.read_only}<span class="ro">{t('ops.read-only')}</span>
            {:else}<Badge tone="warning" label={t('ops.write-access')} />{/if}
          {/if}
        {/snippet}
      </CardTitle>

      {#if !st.selected}
        <EmptyState title={t('ops.no-tool-selected')} />
      {:else}
        <div class="insp-head">
          <span class="mono tool-id">{st.selected.id}</span>
          {#if st.selected.reason}<span class="insp-reason">{st.selected.reason}</span>{/if}
          {#if st.selected.description.trim()}<DescriptionDetail raw={st.selected.description} />{/if}
        </div>

        <div class="seg-wrap" aria-label={t('ops.inspector-mode')}>
          <Segmented options={['Input Schema', t('ops.start-trial-call')]} bind:value={st.tab} />
        </div>

        {#if st.tab === 0}
          <CodeBlock title="INPUT SCHEMA" code={pretty(st.selected.input_schema)} onCopied={() => toast(t('ops.copied-schema'))} />
          <div><Button variant="primary" onclick={() => (st.tab = 1)}>{t('ops.try-this-tool')}</Button></div>
        {:else}
          <div class="stack">
            <div class="row-between">
              <span class="h">{t('ops.arguments-json')}</span>
              <Button size="sm" onclick={() => { st.argsText = initialArgsForTool(st.selected!); st.invokeError = '' }}>{t('ops.example-args')}</Button>
            </div>
            <textarea class="ta mono" rows="6" spellcheck="false" bind:value={st.argsText}></textarea>
          </div>

          <div class="stack">
            <span class="h">{t('ops.field-trimming')}</span>
            <input class="inp mono" placeholder={t('ops.field-trimming-placeholder')} bind:value={st.fieldsText} />
          </div>

          <div class="invoke-row">
             {#if simRepoKey}<span>{t('ops.playground-sim-execution')}</span>{/if}
            <Button variant="primary" disabled={st.invoking || !!simRepoKey} onclick={runInvoke}>{st.invoking ? t('ops.invoking') : t('ops.invoke')}</Button>
          </div>

          {#if st.invokeError}<AlertBox tone="danger" title={t('ops.invoke-failed')} detail={st.invokeError} />{/if}

          {#if st.invocation}
            <CodeBlock
              title={`RESPONSE · ${st.invocation.protocol} · ${st.invocation.duration_ms} ms`}
              code={pretty(st.invocation.data)}
              onCopied={() => toast(t('ops.copied-invoke-result'))}
            />
          {/if}
        {/if}
      {/if}
    </Card>
  </div>
</div>


<style>
  .count { font-size: 12.5px; color: var(--sail-ink-muted); white-space: nowrap; }
  .cols { display: flex; align-items: flex-start; width: 100%; gap: 24px; }
  .col { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 24px; }

  .kbd { font-size: 11.5px; color: var(--sail-ink-faint); }
  .ta { width: 100%; padding: 8px 10px; font-size: 13px; line-height: 1.5; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-body); outline: none; resize: vertical; font-family: inherit; }
  .ta.mono { font-size: 12px; }
  .ta::placeholder, .inp::placeholder { color: var(--sail-ink-faint); }
  .ta:focus, .inp:focus { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  .inp { width: 100%; height: 32px; padding: 0 10px; font-size: 12px; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-body); outline: none; }

  .ctx { display: flex; flex-direction: column; width: 100%; gap: 5px; }
  .ctx-lbl { font-size: 12px; font-weight: 600; color: var(--sail-ink-muted); }
  .demo-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .demo-btns { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .rule { width: 100%; height: 1px; background: var(--sail-divider); }
  .selectors { display: flex; flex-wrap: wrap; align-items: center; width: 100%; gap: 12px; }
  .field { display: flex; align-items: center; gap: 6px; }
  .lbl { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .sel { display: inline-flex; }
  .sel :global(.wrap) { width: 100%; }
  .footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; gap: 12px; }
  .check { display: inline-flex; align-items: center; gap: 8px; font-size: 12.5px; color: var(--sail-ink-body); cursor: pointer; }
  .check input { accent-color: var(--sail-accent); margin: 0; }

  .pad-alert { padding: 16px 20px; }
  .pad20 { padding: 20px; }
  .busy { display: flex; flex-direction: column; align-items: center; padding: 32px 20px; gap: 8px; }
  .spin-row { display: inline-flex; align-items: center; gap: 8px; }
  .spin-lbl { font-size: 13px; color: var(--sail-ink-body); }
  .busy-sub { font-size: 13px; color: var(--sail-ink-muted); }

  .banner { display: flex; flex-direction: column; width: 100%; padding: 14px 20px; gap: 4px; background: var(--sail-bg-subtle); border-bottom: 1px solid var(--sail-divider); }
  .sum { font-size: 13px; line-height: 1.48; font-weight: 500; color: var(--sail-ink-strong); }
  .follow { font-size: 12.5px; color: var(--sail-warning-ink); }

  .hit { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 13px 20px; gap: 14px; border: 0; border-bottom: 1px solid var(--sail-divider); background: transparent; text-align: left; cursor: pointer; }
  .hit.last { border-bottom: 0; }
  .hit:hover:not(.on) { background: var(--sail-bg-hover); }
  .hit.on { background: var(--sail-accent-soft); }
  .hit-main { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 4px; }
  .hit-head { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .idx { font-size: 11.5px; font-weight: 600; color: var(--sail-ink-faint); }
  .hit-name { font-size: 13px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .hit-name.on { color: var(--sail-accent); }
  .hit-srv { font-size: 11.5px; color: var(--sail-ink-faint); white-space: nowrap; }
  .hit-reason { font-size: 12.5px; line-height: 1.42; color: var(--sail-ink-muted); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .noshrink { flex-shrink: 0; }

  .ro { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .insp-head { display: flex; flex-direction: column; width: 100%; gap: 8px; }
  .tool-id { font-size: 14px; font-weight: 700; color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .insp-reason { font-size: 12.5px; line-height: 1.45; color: var(--sail-accent); }
  .seg-wrap { display: flex; }
  .stack { display: flex; flex-direction: column; width: 100%; gap: 6px; }
  .row-between { display: flex; align-items: center; justify-content: space-between; width: 100%; }
  .h { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
  .invoke-row { display: flex; align-items: center; gap: 10px; }

</style>
