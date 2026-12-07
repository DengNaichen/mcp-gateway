<script lang="ts">
  // renderOverviewLogDrawer (drawers.go).
  import { bindEventRepository } from '$data/events'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { scenario } from '$data/scenario.svelte'
  import { reposStore } from '../repos/store.svelte'
  import { openPlayground } from '../playground/state.svelte'
  import type { Event, Tool } from '$data/types'
  import { AlertBox, Button, KeyValueRow, StatusDot, SubtleCard } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { agentName, matchedBoundRepo, parseEventDetail, replayRepoKey } from '../logs/parse'
  import { formatTime, statusDotColor } from '@mcp-gateway/ui/views/logs'
  import DrawerShell from './DrawerShell.svelte'
  import { statusAndKind } from './logic'
  import { ov } from './state.svelte'

  let { ev, toolByID }: { ev: Event; toolByID: Map<string, Tool> } = $props()

  const s = $derived(scenario())
  const parsed = $derived(parseEventDetail(ev, toolByID))
  const labels = $derived(statusAndKind(ev))
  const title = $derived(ev.title.trim() || ev.id)
  const sc = $derived(parsed.scope)
  const repos = $derived(reposStore(s).repositories)
  const canBind = $derived(
    !!sc && matchedBoundRepo(repos, sc) === null && (sc.repoId === '' || sc.repoId === '*') &&
      (sc.root !== '' || sc.gitCommonDir !== ''),
  )
  const repoLbl = $derived(sc ? sc.repoName || sc.root : '')

  async function bind() {
    if (ov.bindingRepo || !sc) return
    ov.bindingRepo = true
    try {
      const repo = await bindEventRepository(ev.id, sc)
      const store = reposStore(s)
      store.scopes.repositories = [...store.repositories.filter(row => row.id !== repo.id), repo]
      toast(t('ops.repo-bound-toast', repo.name))
      ov.drawerOpen = false
    } catch (error) {
      toast(String(error), 'danger')
    } finally {
      ov.bindingRepo = false
    }
  }
  function replay() {
    ov.drawerOpen = false
    openPlayground(ev.title, replayRepoKey(repos, sc))
  }
  function openLogs() {
    ov.drawerOpen = false
    route.go(`/app/logs/event/${ev.id}`)
  }
</script>

<DrawerShell>
  {#snippet header()}
    <StatusDot color={statusDotColor(ev.status)} />
    <span class="h">{t('overview.detail.title')}</span>
  {/snippet}

  {#snippet body()}
    <div class="titles">
      <span class="t">{title}</span>
      <span class="m">{labels.kindText} · {labels.stText} · {ev.duration_ms} ms · {formatTime(ev.time)}</span>
    </div>

    <SubtleCard>
      <KeyValueRow key={t('overview.detail.status')} value={labels.stText} />
      {#if sc}
        {#if sc.agent}<KeyValueRow key={t('overview.detail.client')} value={agentName(sc.agent)} />{/if}
        {#if repoLbl}<KeyValueRow key={t('overview.detail.repo')} value={repoLbl} mono />{/if}
      {/if}
      {#if parsed.promptTokens !== undefined || parsed.outputTokens !== undefined}
        {@const pt = parsed.promptTokens ?? 0}
        {@const ot = parsed.outputTokens ?? 0}
        <KeyValueRow key={t('overview.detail.tokens')} value={`${pt + ot} tok (${pt} in · ${ot} out)`} mono />
      {:else if parsed.model}
        <KeyValueRow key={t('overview.detail.model')} value={parsed.model} mono />
      {/if}
    </SubtleCard>

    {#if parsed.error}<AlertBox tone="danger" detail={parsed.error} />{/if}
    {#if parsed.summary}<AlertBox tone="info" detail={parsed.summary} />{/if}
    {#if parsed.question}<AlertBox tone="warning" detail={parsed.question} />{/if}

    {#if parsed.tools.length > 0}
      <div class="tools">
        <span class="tl">{t('overview.detail.matched_tools')}</span>
        <div class="hit-list">
          {#each parsed.tools as mt, i (i)}
            <div class="hit" class:last={i === parsed.tools.length - 1}>
              <span class="hid mono">{mt.id || mt.name}</span>
              {#if mt.reason}<span class="hr">{mt.reason}</span>{/if}
            </div>
          {/each}
        </div>
      </div>
    {/if}
  {/snippet}

  {#snippet actions()}
    {#if canBind}
      <Button size="sm" disabled={ov.bindingRepo} onclick={bind}>{ov.bindingRepo ? t('overview.detail.binding') : t('overview.detail.bind_repo')}</Button>
    {/if}
    {#if ev.kind === 'discover' && ev.title.trim()}
      <Button size="sm" onclick={replay}>{t('overview.detail.replay')}</Button>
    {/if}
    <Button size="sm" onclick={openLogs}>{t('overview.detail.log_details')}<Icon name="arrowUpRight" size={12} /></Button>
  {/snippet}
</DrawerShell>

<style>
  .h { font-size: var(--sail-text-md); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); }
  .titles { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-1); }
  .t { font-size: var(--sail-text-md); font-weight: var(--sail-weight-semibold); line-height: var(--sail-leading-normal); color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .m { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; }
  .tools { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-2); }
  .tl { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); }
  .hit-list { display: flex; flex-direction: column; width: 100%; border-radius: var(--sail-radius-md); border: 1px solid var(--sail-divider); background: var(--sail-bg-subtle); overflow: hidden; }
  .hit { display: flex; flex-direction: column; width: 100%; padding: var(--sail-space-2) var(--sail-space-3); gap: 2px; border-bottom: 1px solid var(--sail-divider); }
  .hit.last { border-bottom: 0; }
  .hid { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .hr { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
