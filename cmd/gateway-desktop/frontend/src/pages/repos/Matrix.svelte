<script lang="ts">
  // matrix_view.go renderReposMatrix: repo × service grant matrix with sticky
  // repo / action columns, drag reorder, per-column hide and per-row menu.
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button, FlushCard } from '@mcp-gateway/ui/sail'
  import Menu, { type MenuItem } from './Menu.svelte'
  import RegistryIcon from '$lib/RegistryIcon.svelte'
  import { reorderIDs, shiftID } from './order'
  import { primaryRepoPath, shortRemoteHint, type ReposStore } from './store.svelte'

  let { store, dragSvc = $bindable('') }: { store: ReposStore; dragSvc?: string } = $props()

  const REPO_W = 216, MIN_SVC_W = 88, ADD_W = 38, ACTION_W = 104
  const ordered = $derived(store.orderedServers)
  const servers = $derived(ordered.visible)
  const hiddenCount = $derived(ordered.all.length - servers.length)
  const minWidth = $derived(REPO_W + servers.length * MIN_SVC_W + (ordered.all.length > 0 ? ADD_W : 0) + ACTION_W)
  let viewport = $state(0)
  const overflow = $derived(viewport > 0 && minWidth > viewport + 1)

  type Row = { key: string; name: string; hint: string; repoIdx: number }
  const rows = $derived<Row[]>([
    { key: '*', name: t('ops.global-default-star'), hint: t('ops.unbound-fallback'), repoIdx: -1 },
    ...store.repositories.map((r, i) => ({
      key: r.id, name: r.name, repoIdx: i,
      hint: shortRemoteHint(r.remote_hint) + (store.rule(r.id) ? '' : t('ops.inherits-global-default')),
    })),
  ])

  let overRow = $state('')
  let overSvc = $state('')
  let dragRepo = $state('')
  let menu = $state<{ pos: { x: number; y: number }; items: MenuItem[]; align: 'left' | 'right' } | null>(null)

  const svcIds = () => ordered.all.map((x) => x.id)
  const repoIds = () => store.repositories.map((r) => r.id)
  const setSvcOrder = (n: string[] | null) => n && store.setMatrix({ service_order: n })
  const setRepoOrder = (n: string[] | null) => n && store.setMatrix({ repo_order: n })
  const hide = (id: string) => store.setMatrix({ service_order: svcIds(), hidden: [...new Set([...store.hidden, id])] })

  function headerMenu(e: MouseEvent, idx: number, id: string, name: string) {
    e.preventDefault()
    const items: MenuItem[] = []
    if (idx > 0) items.push({ label: t('ops.matrix-move-left'), onchoose: () => setSvcOrder(shiftID(svcIds(), id, -1)) })
    if (idx < servers.length - 1) items.push({ label: t('ops.matrix-move-right'), onchoose: () => setSvcOrder(shiftID(svcIds(), id, 1)) })
    items.push({ label: t('ops.matrix-hide-col', name), onchoose: () => hide(id) })
    menu = { pos: { x: e.clientX, y: e.clientY }, items, align: 'left' }
  }

  function moreMenu(e: MouseEvent, repoIdx: number) {
    const repo = store.repositories[repoIdx]
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const items: MenuItem[] = []
    if (repoIdx > 0) items.push({ label: t('ops.matrix-move-up'), onchoose: () => setRepoOrder(shiftID(repoIds(), repo.id, -1)) })
    if (repoIdx < store.repositories.length - 1) items.push({ label: t('ops.matrix-move-down'), onchoose: () => setRepoOrder(shiftID(repoIds(), repo.id, 1)) })
    if (primaryRepoPath(repo)) items.push({ label: t('ops.reveal-in-finder'), onchoose: () => {} })
    items.push({ label: t('ops.remove-repo-binding'), onchoose: () => (store.deleteRepo = { id: repo.id, name: repo.name }) })
    menu = { pos: { x: r.right, y: r.bottom + 4 }, items, align: 'right' }
  }

  const note = $derived(
    (hiddenCount > 0 ? t('ops.matrix-hidden-cols-note', hiddenCount) + ' · ' : '') + t('ops.matrix-drag-order-hint'),
  )
</script>

{#each store.observed as obs, i (obs.fingerprint || i)}
  <div class="observed">
    <span class="obs-label">{t('ops.recent-request-unbound')}</span>
    <span class="obs-name ellipsis" title={obs.root}>{obs.name}</span>
    <Button size="sm" disabled={store.busy} onclick={() => store.bindObserved(i)}>{t('ops.bind-and-add')}</Button>
  </div>
{/each}

{#if ordered.all.length === 0}
  <span class="none">{t('ops.no-mcp-services')}</span>
{/if}

<FlushCard>
  <div class="scroll sail-scroll" bind:clientWidth={viewport}>
    <div class="grid" style:min-width="{minWidth}px">
      <div class="hrow">
        <div class="repo-h sticky-l" class:edge-r={overflow}>
          <span class="h-text">{t('ops.repo-label')}</span>
        </div>
        {#each servers as sv, ci (sv.id)}
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div
            class="svc-h" class:over={overSvc === sv.id && dragSvc !== sv.id}
            draggable="true"
            ondragstart={(e) => { dragSvc = sv.id; e.dataTransfer?.setData('text/plain', sv.id) }}
            ondragend={() => { dragSvc = ''; overSvc = '' }}
            ondragover={(e) => { if (dragSvc) { e.preventDefault(); overSvc = sv.id } }}
            ondragleave={() => (overSvc = '')}
            ondrop={(e) => { e.preventDefault(); setSvcOrder(reorderIDs(svcIds(), dragSvc, sv.id)); dragSvc = ''; overSvc = '' }}
            oncontextmenu={(e) => headerMenu(e, ci, sv.id, sv.name)}
          >
            <RegistryIcon id={sv.id} name={sv.name} compact glyph="server" />
            <span class="svc-name ellipsis" title={sv.name}>{sv.name}</span>
            <button class="hide" type="button" aria-label={t('ops.matrix-hide-col', sv.name)} title={t('ops.matrix-hide-col', sv.name)} onclick={() => hide(sv.id)}>×</button>
          </div>
        {/each}
        {#if ordered.all.length > 0}
          <div class="add-col">
            <button class="add-btn" type="button" aria-label={t('ops.matrix-add-col')} title={t('ops.matrix-add-col')} onclick={() => (store.columnsOpen = !store.columnsOpen)}>+</button>
          </div>
        {/if}
        <div class="act-h sticky-r" class:edge-l={overflow} class:grow={servers.length === 0}>
          <span class="act-text">{t('ops.matrix-actions')}</span>
          <span class="slot"></span>
        </div>
      </div>

      {#if ordered.all.length > 0 && servers.length === 0}
        <div class="all-hidden"><span>{t('ops.matrix-all-hidden')}</span></div>
      {/if}

      {#each rows as row, ri (row.key)}
        {@const pinned = row.key === '*'}
        {@const grants = store.effective(row.key)}
        {@const d = store.draft(row.key)}
        {@const last = ri === rows.length - 1}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div
          class="row" class:last class:drop={overRow === row.key && dragRepo !== row.key}
          draggable={!pinned}
          ondragstart={(e) => { if (pinned) return; dragRepo = row.key; e.dataTransfer?.setData('text/plain', row.key) }}
          ondragend={() => { dragRepo = ''; overRow = '' }}
          ondragover={(e) => { if (!pinned && dragRepo) { e.preventDefault(); overRow = row.key } }}
          ondragleave={() => (overRow = '')}
          ondrop={(e) => { if (pinned) return; e.preventDefault(); setRepoOrder(reorderIDs(repoIds(), dragRepo, row.key)); dragRepo = ''; overRow = '' }}
        >
          <div class="repo-c sticky-l" class:edge-r={overflow}>
            <span class="lead">
              {#if pinned}
                <span class="star">★</span>
              {:else}
                <svg class="grip" viewBox="0 0 12 12" width="11" height="11" fill="currentColor"><circle cx="4" cy="2.5" r="1" /><circle cx="8" cy="2.5" r="1" /><circle cx="4" cy="6" r="1" /><circle cx="8" cy="6" r="1" /><circle cx="4" cy="9.5" r="1" /><circle cx="8" cy="9.5" r="1" /></svg>
              {/if}
            </span>
            <div class="rtext">
              <div class="rline">
                <span class="rname ellipsis" title={row.name}>{row.name}</span>
                {#if grants.length > 0}<span class="rcount tnum">{grants.length}</span>{/if}
              </div>
              <span class="rhint ellipsis" title={row.hint}>{row.hint}</span>
            </div>
          </div>

          {#each servers as sv (sv.id)}
            {@const checked = grants.some((g) => g.server_id === sv.id)}
            <button
              type="button"
              class="cell"
              role="checkbox"
              aria-checked={checked}
              aria-label="{row.name} · {sv.name}"
              title={d.dirty ? t('ops.save-or-reset-pending') : undefined}
              disabled={d.dirty}
              onclick={() => store.toggleCell(row.key, sv.id, !checked)}
            >
              <span class="cb" class:on={checked} aria-hidden="true">
                {#if checked}
                  <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m3.5 8.5 3 3 6-7" /></svg>
                {/if}
              </span>
            </button>
          {/each}

          {#if ordered.all.length > 0}<div class="add-col"></div>{/if}

          <div class="act-c sticky-r" class:edge-l={overflow} class:grow={servers.length === 0}>
            <button class="details" type="button" aria-label={t('ops.details-for', row.name)} onclick={() => store.select(row.key)}>{t('ops.details')}</button>
            {#if pinned}
              <span class="slot"></span>
            {:else}
              <button class="more" type="button" aria-label={t('ops.more-actions-for', row.name)} onclick={(e) => moreMenu(e, row.repoIdx)}>⋯</button>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  </div>

  <div class="foot">
    <button class="add-repo" type="button" disabled={store.busy} onclick={() => store.pickAndBindLocalRepo()}>
      {store.busy ? t('ops.adding') : t('ops.matrix-add-repo-inline')}
    </button>
    <span class="note ellipsis">{note}</span>
  </div>
</FlushCard>

<Menu pos={menu?.pos ?? null} items={menu?.items ?? []} align={menu?.align} onclose={() => (menu = null)} />

<style>
  .observed { display: flex; align-items: center; width: 100%; padding: var(--sail-space-3) var(--sail-space-4); gap: var(--sail-space-3); border-bottom: 1px solid var(--sail-divider); }
  .obs-label { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); flex-shrink: 0; }
  .obs-name { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .none { font-size: var(--sail-text-sm); color: var(--sail-ink-muted); }

  .scroll { width: 100%; overflow-x: auto; }
  .grid { display: flex; flex-direction: column; width: 100%; flex-shrink: 0; }

  .hrow { display: flex; align-items: center; width: 100%; height: 40px; background: var(--sail-bg-subtle); border-bottom: 1px solid var(--sail-divider); }
  .row {
    display: flex;
    align-items: center;
    width: 100%;
    height: 48px;
    background: var(--sail-bg-surface);
    border-bottom: 1px solid var(--sail-divider);
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .row.last { border-bottom-color: transparent; }
  .row:hover { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .row.drop { box-shadow: inset 0 2px 0 var(--sail-accent); }

  .sticky-l { position: sticky; left: 0; z-index: var(--sail-z-sticky); }
  .sticky-r { position: sticky; right: 0; z-index: var(--sail-z-sticky); }
  .edge-r { border-right: 1px solid var(--sail-divider); }
  .edge-l { border-left: 1px solid var(--sail-divider); }

  .repo-h { width: 216px; height: 100%; flex-shrink: 0; display: flex; align-items: center; padding: 0 var(--sail-space-3) 0 28px; background: var(--sail-bg-subtle); }
  .h-text, .act-text { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); white-space: nowrap; }
  .svc-h {
    position: relative;
    flex: 1 1 88px;
    min-width: 88px;
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0 var(--sail-space-1_5);
    gap: var(--sail-space-1);
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .svc-h:hover { background: var(--sail-bg-hover); transition-duration: 0ms; }
  .svc-h.over { box-shadow: inset 2px 0 0 var(--sail-accent); }
  .svc-name { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); flex-shrink: 1; }
  .hide {
    position: absolute;
    top: 2px;
    right: 2px;
    width: 20px;
    height: 20px;
    padding: 0;
    display: inline-flex;
    opacity: 0;
    align-items: center;
    justify-content: center;
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    font-size: var(--sail-text-xs);
    line-height: var(--sail-leading-none);
    color: var(--sail-ink-muted);
    transition: opacity var(--sail-duration-hover-out) var(--sail-ease) 0ms, background-color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .svc-h:hover .hide { opacity: 1; transition-delay: 150ms, 0ms; }
  .svc-h:focus-within .hide { opacity: 1; transition-delay: 0ms, 0ms; }
  .hide:hover { background: var(--sail-bg-muted); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .hide:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .add-col { width: 38px; height: 100%; flex-shrink: 0; display: flex; align-items: center; justify-content: center; }
  .add-btn {
    width: var(--sail-control-h-xs);
    height: var(--sail-control-h-xs);
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--sail-radius-sm);
    border: 1px solid var(--sail-border-strong);
    background: transparent;
    font-size: var(--sail-text-sm);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-muted);
    transition: background-color var(--sail-duration-fast) var(--sail-ease), border-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .add-btn:hover { background: var(--sail-accent-soft); border-color: var(--sail-accent); color: var(--sail-accent); }
  .add-btn:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }

  .act-h, .act-c { flex: 0 0 104px; min-width: 104px; height: 100%; display: flex; align-items: center; justify-content: flex-end; padding: 0 var(--sail-space-3) 0 var(--sail-space-2); gap: var(--sail-space-1); }
  .act-h.grow, .act-c.grow { flex: 1 0 104px; }
  .act-h { background: var(--sail-bg-subtle); }
  .act-c { background: inherit; }
  .act-h .act-text { width: 54px; text-align: center; flex-shrink: 0; }
  .slot { width: var(--sail-control-h-xs); height: var(--sail-control-h-xs); flex-shrink: 0; }

  .all-hidden { display: flex; width: 100%; padding: var(--sail-space-4); background: var(--sail-bg-surface); font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }

  .repo-c { width: 216px; height: 100%; flex-shrink: 0; display: flex; align-items: center; padding: 0 var(--sail-space-3) 0 var(--sail-space-2); gap: var(--sail-space-1); background: inherit; }
  .lead { width: 16px; height: 20px; display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0; }
  .star { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
  .grip { color: var(--sail-ink-faint); cursor: grab; transition: color var(--sail-duration-fast) var(--sail-ease); }
  .row:hover .grip { color: var(--sail-ink-muted); }
  .rtext { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 1px; }
  .rline { display: flex; align-items: center; width: 100%; gap: var(--sail-space-1); }
  .rname { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); flex-shrink: 1; }
  .rcount { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); flex-shrink: 0; }
  .rhint { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); }
  .cell {
    flex: 1 1 88px;
    min-width: 88px;
    height: 100%;
    padding: 0;
    border: 0;
    background: transparent;
    display: flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
  }
  .cell:disabled { cursor: default; }
  .cell:focus-visible { outline: none; }
  .cell:focus-visible .cb { box-shadow: var(--sail-focus-ring-shadow); border-color: var(--sail-accent); }
  .cell:hover:not(:disabled) .cb:not(.on) { border-color: var(--sail-accent); transition-duration: 0ms; }
  .cb {
    width: 16px;
    height: 16px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    border-radius: var(--sail-radius-xs);
    border: 1px solid var(--sail-border-strong);
    background: var(--sail-bg-control);
    color: var(--sail-on-accent);
    transition:
      background-color var(--sail-duration-hover-out) var(--sail-ease),
      border-color var(--sail-duration-hover-out) var(--sail-ease),
      box-shadow var(--sail-duration-hover-out) var(--sail-ease);
  }
  .cb.on { background: var(--sail-accent); border-color: var(--sail-accent); }
  .cell:disabled .cb { opacity: 0.45; }

  .details {
    width: 54px;
    height: var(--sail-control-h-sm);
    padding: 0;
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: transparent;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-body);
    flex-shrink: 0;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .details:hover { background: var(--sail-bg-muted); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .details:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .more {
    width: var(--sail-control-h-xs);
    height: var(--sail-control-h-xs);
    padding: 0;
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    font-size: var(--sail-text-md);
    color: var(--sail-ink-muted);
    flex-shrink: 0;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .more:hover { background: var(--sail-bg-muted); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .more:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }

  .foot { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-2) var(--sail-space-3); gap: var(--sail-space-3); background: var(--sail-bg-subtle); border-top: 1px solid var(--sail-divider); }
  .add-repo {
    padding: var(--sail-space-1) var(--sail-space-2);
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: transparent;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-body);
    white-space: nowrap;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .add-repo:hover:not(:disabled) { background: var(--sail-bg-hover); color: var(--sail-accent); }
  .add-repo:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .add-repo:disabled { opacity: 0.45; cursor: default; }
  .note { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
</style>
