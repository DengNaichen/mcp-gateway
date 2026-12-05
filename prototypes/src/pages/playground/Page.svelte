<script lang="ts">
  // cmd/gateway-desktop/internal/playground/playground.go
  import type { PageProps } from '../index'
  import { t } from '$lib/i18n'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { servers } from '$lib/mock/services'
  import { discover, eligibleTools, initialArgsForTool, invoke, playgroundRepos } from '$lib/mock/playground'
  import type { Schemas } from '$lib/mock/types'
  import {
    AlertBox, Badge, Button, Card, CardTitle, CodeBlock, DescriptionDetail, DescSummary, EmptyState,
    FlushCard, ListCardHeader, QuietStatus, SectionHeader, Segmented, Select,
  } from '$lib/sail'
  import PolicyPanel from './PolicyPanel.svelte'

  let { path: _path }: PageProps = $props()

  type Selection = Schemas['Selection']
  const s = $derived(scenario())
  const pretty = (v: unknown) => JSON.stringify(v, null, 2)

  // ---- state (PlaygroundState)
  let intent = $state('')
  let context = $state('')
  let showContext = $state(false)
  let includeDemo = $state(false)
  let rawScope = $state('')
  let rawRepo = $state('')

  let routing = $state(false)
  let routeError = $state('')
  let result = $state<Schemas['DiscoverResult'] | null>(null)

  let selected = $state<Selection | null>(null)
  let tab = $state(0)
  let argsText = $state('{}')
  let fieldsText = $state('')
  let invoking = $state(false)
  let invokeError = $state('')
  let invocation = $state<Schemas['InvokeResult'] | null>(null)
  let toast = $state('')

  // ---- view model (buildPlaygroundViewModel)
  const allLabel = $derived(t('ops.all-enabled-services'))
  const scopeOptions = $derived.by(() => {
    const out = [{ label: allLabel, id: '' }]
    for (const srv of servers(s)) {
      if (!srv.enabled || (srv.demo && !includeDemo)) continue
      out.push({ label: `${srv.name} (${srv.id})${srv.demo ? t('ops.demo-suffix') : ''}`, id: srv.id })
    }
    return out
  })
  const scopeLabel = $derived(scopeOptions.some((o) => o.label === rawScope) ? rawScope : allLabel)
  const selectedServiceId = $derived(scopeOptions.find((o) => o.label === scopeLabel)?.id ?? '')

  const repoOptions = $derived.by(() => {
    const out: { label: string; key: string }[] = [
      { label: t('ops.admin-all'), key: '' },
      { label: t('ops.unbound-new-repo'), key: '*' },
    ]
    for (const r of playgroundRepos(s)) {
      let label = r.name || r.id
      if (r.name && out.some((o) => o.label === label)) label = `${r.name} (${r.id})`
      out.push({ label, key: r.id })
    }
    return out
  })
  const repoLabel = $derived(repoOptions.some((o) => o.label === rawRepo) ? rawRepo : repoOptions[0].label)
  const simRepoKey = $derived(repoOptions.find((o) => o.label === repoLabel)?.key ?? '')
  const repoLabelToKey = $derived(Object.fromEntries(repoOptions.map((o) => [o.label, o.key])))
  const eligibleCount = $derived(eligibleTools(s, { serviceId: selectedServiceId, repoKey: simRepoKey, includeDemo }).length)
  const serverName = (id: string) => servers(s).find((x) => x.id === id)?.name || id

  const demoExamples = $derived([
    { short: t('ops.sample-short-errors'), intent: t('ops.sample-intent-errors') },
    { short: t('ops.sample-short-ownership'), intent: t('ops.sample-intent-ownership') },
    { short: t('ops.sample-short-deploys'), intent: t('ops.sample-intent-deploys') },
  ])

  function clearSelection() {
    result = null
    selected = null
    invocation = null
  }

  function selectTool(sel: Selection) {
    selected = sel
    tab = 0
    argsText = initialArgsForTool(sel)
    fieldsText = ''
    invokeError = ''
    invocation = null
  }

  function notify(msg: string) {
    toast = msg
    setTimeout(() => (toast = ''), 1600)
  }

  function useExample(ex: { intent: string }) {
    intent = ex.intent
    includeDemo = true
    rawScope = ''
    rawRepo = ''
    clearSelection()
    routeError = ''
    invokeError = ''
  }

  async function runDiscover() {
    if (!intent.trim() || routing) return
    const sc = s
    routing = true
    routeError = ''
    clearSelection()
    invokeError = ''
    try {
      const res = await discover(sc, {
        intent, context, include_demo: includeDemo,
        services: selectedServiceId ? [selectedServiceId] : undefined,
        sim_scope: { repo_key: simRepoKey },
      })
      result = res
      if (res.tools && res.tools.length > 0) selectTool(res.tools[0])
    } catch (e) {
      routeError = e instanceof Error ? e.message : String(e)
    } finally {
      routing = false
    }
  }

  async function runInvoke() {
    if (invoking || !selected) return
    let parsed: Record<string, never>
    try {
      parsed = JSON.parse(argsText.trim() || '{}') ?? {}
    } catch (e) {
      invokeError = t('ops.invalid-json-arguments', e instanceof Error ? e.message : String(e))
      return
    }
    const fields = fieldsText.split(',').map((x) => x.trim()).filter(Boolean)
    invoking = true
    invokeError = ''
    invocation = null
    try {
      invocation = await invoke(s, { tool_id: selected.id, arguments: parsed, fields })
    } catch (e) {
      invokeError = e instanceof Error ? e.message : String(e)
    } finally {
      invoking = false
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
    result
      ? t('ops.candidates-with-latency', result.eligible, result.duration_ms) +
        (result.prompt_tokens + result.output_tokens > 0 ? ` · ${result.prompt_tokens + result.output_tokens} tok` : '')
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

      <textarea class="ta" rows="3" placeholder={t('ops.task-intent-placeholder')} bind:value={intent} onkeydown={onIntentKey}></textarea>

      {#if showContext}
        <div class="ctx">
          <span class="ctx-lbl">{t('ops.extra-context')}</span>
          <textarea class="ta" rows="2" placeholder={t('ops.extra-context-placeholder')} bind:value={context}></textarea>
        </div>
      {/if}

      <div class="demo-row">
        <Button size="sm" onclick={() => (showContext = !showContext)}>{showContext ? t('ops.context-close') : t('ops.context-open')}</Button>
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
            <Select options={scopeOptions.map((o) => o.label)} value={scopeLabel} onchange={(v) => { rawScope = v; clearSelection() }} />
          </span>
        </div>
        <div class="field">
          <span class="lbl">{t('ops.repo-label')}</span>
          <span class="sel" style:min-width="156px">
            <Select options={repoOptions.map((o) => o.label)} value={repoLabel} onchange={(v) => { rawRepo = v; clearSelection() }} />
          </span>
        </div>
      </div>

      <div class="footer">
        <label class="check">
          <input type="checkbox" bind:checked={includeDemo} onchange={clearSelection} />
          <span>{t('ops.demo-tools')}</span>
        </label>
        <Button variant="primary" disabled={!intent.trim() || routing} onclick={runDiscover}>
          {routing ? t('ops.routing-in-progress') : t('ops.start-routing')}
        </Button>
      </div>
    </Card>

    <!-- Results -->
    <FlushCard>
      <ListCardHeader title={t('ops.routing-result')} note={headerNote}>
        {#snippet right()}
          {#if result}
            {#if result.status === 'selected'}
              <QuietStatus label={t('ops.routing-matched')} dotColor="var(--sail-success-dot)" textColor="var(--sail-ink-strong)" />
            {:else if result.status === 'needs_context'}
              <Badge tone="warning" label={t('ops.routing-needs-more')} />
            {:else if result.status === 'error' || result.status === 'failed'}
              <Badge tone="danger" label={statusLabel(result.status)} />
            {:else}
              <QuietStatus label={statusLabel(result.status)} dotColor="var(--sail-ink-faint)" textColor="var(--sail-ink-muted)" />
            {/if}
          {/if}
        {/snippet}
      </ListCardHeader>

      {#if routeError}
        <div class="pad-alert"><AlertBox tone="danger" title={t('ops.routing-failed')} detail={routeError} /></div>
      {/if}

      {#if routing}
        <div class="busy">
          <span class="spin-row"><span class="spinner"></span><span class="spin-lbl">{t('ops.discovering-tools')}</span></span>
          <span class="busy-sub">{t('ops.evaluating-candidates')}</span>
        </div>
      {:else if !result}
        {#if !routeError}
          <div class="pad20"><EmptyState title={t('ops.no-routing-yet')} /></div>
        {/if}
      {:else}
        {#if result.summary || result.question}
          <div class="banner">
            {#if result.summary}<span class="sum">{result.summary}</span>{/if}
            {#if result.question}<span class="follow">{t('ops.suggested-followup', result.question)}</span>{/if}
          </div>
        {/if}
        {#if !result.tools || result.tools.length === 0}
          <div class="pad20"><EmptyState title={t('ops.no-tool-matched')} /></div>
        {:else}
          {#each result.tools as sel, idx (sel.id)}
            {@const on = selected?.id === sel.id}
            <button class="hit" class:on class:last={idx === result.tools.length - 1} type="button" onclick={() => selectTool(sel)}>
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

    <PolicyPanel repoOptions={repoOptions.map((o) => o.label)} {repoLabelToKey} />
  </div>

  <div class="col">
    <!-- Inspector -->
    <Card>
      <CardTitle title={t('ops.tool-inspector')}>
        {#snippet right()}
          {#if selected}
            {#if selected.read_only}<span class="ro">{t('ops.read-only')}</span>
            {:else}<Badge tone="warning" label={t('ops.write-access')} />{/if}
          {/if}
        {/snippet}
      </CardTitle>

      {#if !selected}
        <EmptyState title={t('ops.no-tool-selected')} />
      {:else}
        <div class="insp-head">
          <span class="mono tool-id">{selected.id}</span>
          {#if selected.reason}<span class="insp-reason">{selected.reason}</span>{/if}
          {#if selected.description.trim()}<DescriptionDetail raw={selected.description} />{/if}
        </div>

        <div class="seg-wrap" aria-label={t('ops.inspector-mode')}>
          <Segmented options={['Input Schema', t('ops.start-trial-call')]} bind:value={tab} />
        </div>

        {#if tab === 0}
          <CodeBlock title="INPUT SCHEMA" code={pretty(selected.input_schema)} onCopied={() => notify(t('ops.copied-schema'))} />
          <div><Button variant="primary" onclick={() => (tab = 1)}>{t('ops.try-this-tool')}</Button></div>
        {:else}
          <div class="stack">
            <div class="row-between">
              <span class="h">{t('ops.arguments-json')}</span>
              <Button size="sm" onclick={() => { argsText = initialArgsForTool(selected!); invokeError = '' }}>{t('ops.example-args')}</Button>
            </div>
            <textarea class="ta mono" rows="6" spellcheck="false" bind:value={argsText}></textarea>
          </div>

          <div class="stack">
            <span class="h">{t('ops.field-trimming')}</span>
            <input class="inp mono" placeholder={t('ops.field-trimming-placeholder')} bind:value={fieldsText} />
          </div>

          <div class="invoke-row">
            <Button variant="primary" disabled={invoking} onclick={runInvoke}>{invoking ? t('ops.invoking') : t('ops.invoke')}</Button>
          </div>

          {#if invokeError}<AlertBox tone="danger" title={t('ops.invoke-failed')} detail={invokeError} />{/if}

          {#if invocation}
            <CodeBlock
              title={`RESPONSE · ${invocation.protocol} · ${invocation.duration_ms} ms`}
              code={pretty(invocation.data)}
              onCopied={() => notify(t('ops.copied-invoke-result'))}
            />
          {/if}
        {/if}
      {/if}
    </Card>
  </div>
</div>

{#if toast}<div class="toast">{toast}</div>{/if}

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
  .spinner { width: 14px; height: 14px; border-radius: 999px; border: 2px solid var(--sail-border); border-top-color: var(--sail-accent); animation: spin 0.8s linear infinite; }
  .spin-lbl { font-size: 13px; color: var(--sail-ink-body); }
  .busy-sub { font-size: 13px; color: var(--sail-ink-muted); }
  @keyframes spin { to { transform: rotate(360deg); } }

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

  .toast { position: fixed; bottom: 56px; left: 50%; transform: translateX(-50%); padding: 8px 14px; border-radius: 8px; background: var(--sail-navy-bg); color: var(--sail-navy-text); font-size: 12.5px; box-shadow: var(--sail-floating-shadow); z-index: 50; }
</style>
