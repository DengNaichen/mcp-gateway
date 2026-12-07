<script lang="ts">
  // list.go renderReposLeftColumn: 284px flush list (global row, bound repos, unbound observed).
  import { t } from '@mcp-gateway/ui/core/i18n'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { Button, FlushCard, GroupHeader } from '@mcp-gateway/ui/sail'
  import Menu, { type MenuItem } from './Menu.svelte'
  import MidTruncate from './MidTruncate.svelte'
  import { primaryRepoPath, shortRemoteHint, type ReposStore } from './store.svelte'

  let { store }: { store: ReposStore } = $props()

  const globalRule = $derived(store.rule('*'))
  const globalSummary = $derived(globalRule && (globalRule.grants?.length ?? 0) > 0 ? t('ops.services-count', globalRule.grants!.length) : t('ops.no-default-service'))
  const globalFaint = $derived(globalSummary === t('ops.no-default-service'))

  function boundSummary(id: string): string {
    const r = store.rule(id)
    if (r) return (r.grants?.length ?? 0) === 0 ? t('ops.no-service') : t('ops.services-count', r.grants!.length)
    const g = store.rule('*')
    if (g && (g.grants?.length ?? 0) > 0) return t('ops.inherited-count', g.grants!.length)
    return t('ops.no-service')
  }

  let menu = $state<{ pos: { x: number; y: number }; items: MenuItem[] } | null>(null)
  function more(e: MouseEvent, id: string) {
    const repo = store.repoOf(id)!
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const items: MenuItem[] = []
    if (primaryRepoPath(repo)) items.push({ label: t('ops.reveal-in-finder'), onchoose: () => {} })
    items.push({ label: t('ops.remove-repo-binding'), onchoose: () => (store.deleteRepo = { id: repo.id, name: repo.name }) })
    menu = { pos: { x: r.right, y: r.bottom + 4 }, items }
  }

  function obsName(o: (typeof store.observed)[number]): string {
    return o.name.trim() || (o.root ? o.root.replace(/\/+$/, '').split('/').pop()! : '') || t('ops.untitled-directory')
  }
  function obsSub(o: (typeof store.observed)[number]): string {
    let sub = o.remote_hint === '' && o.root !== '' ? o.root : shortRemoteHint(o.remote_hint)
    if (o.last_agent) sub = o.last_agent + ' · ' + sub
    return sub
  }
</script>

<div class="col">
  <FlushCard>
    <button class="global" class:sel={store.selectedKey === '*'} type="button" onclick={() => (store.selectedKey = '*')}>
      <span class="gtext">
        <span class="gtitle ellipsis">{t('ops.global-default')}</span>
        <span class="gsub ellipsis">{t('ops.unbound-fallback')}</span>
      </span>
      <span class="sum tnum" class:faint={globalFaint}>{globalSummary}</span>
    </button>

    <GroupHeader label={t('ops.bound-repos')} count={store.repositories.length} padX={16} />
    {#if store.repositories.length === 0}
      <div class="none"><span>{t('ops.no-bound-repos')}</span></div>
    {:else}
      {#each store.repositories as repo, i (repo.id)}
        {@const sel = store.selectedKey === repo.id}
        {@const path = primaryRepoPath(repo)}
        <div class="rrow" class:sel class:line={i < store.repositories.length - 1}>
          <button class="rsel" type="button" onclick={() => (store.selectedKey = repo.id)}>
            <span class="rtext">
              <span class="rname ellipsis">{repo.name}</span>
              <span class="rsub ellipsis">{shortRemoteHint(repo.remote_hint)}</span>
            </span>
            <span class="sum tnum">{boundSummary(repo.id)}</span>
          </button>
          {#if path}
            <button class="ib" type="button" aria-label={t('ops.reveal-in-finder-for', repo.name)} title={path}><Icon name="arrowUpRight" size={14} /></button>
          {/if}
          <button class="ib dots" type="button" aria-label={t('ops.more-actions-for', repo.name)} onclick={(e) => more(e, repo.id)}>⋯</button>
        </div>
      {/each}
    {/if}

    {#if store.observed.length > 0}
      <GroupHeader label={t('ops.recent-request-unbound')} count={store.observed.length} padX={16} />
      {#each store.observed as o, i (o.fingerprint || `obs-${i}`)}
        <div class="orow" class:line={i < store.observed.length - 1}>
          <span class="rtext">
            <span class="oname ellipsis">{obsName(o)}</span>
            <span class="osub"><MidTruncate text={obsSub(o)} title={o.root} /></span>
          </span>
          <Button size="sm" disabled={store.busy} onclick={() => store.bindObserved(i)}>{t('ops.bind')}</Button>
        </div>
      {/each}
    {/if}
  </FlushCard>
</div>
<Menu pos={menu?.pos ?? null} items={menu?.items ?? []} align="right" onclose={() => (menu = null)} />

<style>
  .col { width: 284px; flex-shrink: 0; }
  .global {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--sail-space-2);
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-4);
    border: 0;
    background: transparent;
    text-align: left;
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .global:hover:not(.sel) { background: var(--sail-bg-hover); }
  .global:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .sel { background: var(--sail-bg-hover); box-shadow: inset 2px 0 0 var(--sail-accent); }
  .gtext, .rtext { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .gtitle { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); }
  .sel .gtitle, .sel .rname { color: var(--sail-ink-strong); }
  .gsub { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); }
  .sum { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); flex-shrink: 0; white-space: nowrap; }
  .sum.faint { color: var(--sail-ink-faint); }
  .none { padding: var(--sail-space-2) var(--sail-space-4) var(--sail-space-4); font-size: var(--sail-text-xs); color: var(--sail-ink-faint); }

  .rrow {
    display: flex;
    align-items: center;
    width: 100%;
    padding: var(--sail-space-2) var(--sail-space-3) var(--sail-space-2) var(--sail-space-4);
    gap: var(--sail-space-1_5);
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .rrow.line, .orow.line { border-bottom: 1px solid var(--sail-divider); }
  .rrow:hover:not(.sel) { background: var(--sail-bg-hover); }
  .rsel { display: flex; align-items: center; justify-content: space-between; flex: 1 1 0; min-width: 0; gap: var(--sail-space-2); padding: 0; border: 0; background: transparent; text-align: left; }
  .rsel:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); border-radius: var(--sail-radius-xs); }
  .rname { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .rsub { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); }
  .ib {
    width: var(--sail-control-h-xs);
    height: var(--sail-control-h-xs);
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    color: var(--sail-ink-muted);
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .ib:hover { background: var(--sail-bg-muted); color: var(--sail-ink-strong); }
  .ib:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .dots { font-size: var(--sail-text-md); }

  .orow { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-2) var(--sail-space-4); gap: var(--sail-space-2); }
  .oname { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .osub { display: flex; min-width: 0; font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); }
</style>
