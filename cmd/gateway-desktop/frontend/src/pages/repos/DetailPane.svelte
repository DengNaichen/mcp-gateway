<script lang="ts">
  // detail.go renderReposRightColumn: header card + default services (draft rule editor).
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Badge, Button, Checkbox, Card, CardTitle, DescSummary, FlushCard, KeyValueRow, ListCardHeader, QuietStatus, SearchField, Segmented, SubtleCard } from '@mcp-gateway/ui/sail'
  import Menu, { type MenuItem } from './Menu.svelte'
  import { toolAccess } from './toolAccess'
  import { primaryRepoPath, type ReposStore } from './store.svelte'

  let { store }: { store: ReposStore } = $props()

  const key = $derived(store.selectedKey)
  const repo = $derived(store.repoOf(key))
  const draft = $derived(store.draft(key))
  const saved = $derived(store.rule(key))
  const inherited = $derived(key !== '*' && !saved && !draft.dirty)
  const effective = $derived(store.effective(key))
  const effectiveByService = $derived(new Map(effective.map((grant) => [grant.server_id, grant])))
  const grants = $derived(inherited ? effective : draft.grants)
  const note = $derived(inherited ? t('ops.not-set-inherits-global')
    : grants.length > 0 ? t('ops.services-count', grants.length) : t('ops.no-default-service'))
  const canSave = $derived(draft.dirty || (key !== '*' && !saved))
  const available = $derived(store.enabledRealServers.filter((s) => !draft.grants.some((g) => g.server_id === s.id)))
  const serverById = $derived(new Map(store.allServers.map((s) => [s.id, s])))

  const TOOLS_PAGE_SIZE = 50
  let toolFilter = $state('')
  let toolLimit = $state(TOOLS_PAGE_SIZE)
  let menu = $state<{ pos: { x: number; y: number }; items: MenuItem[] } | null>(null)

  $effect(() => {
    draft.expanded
    toolFilter = ''
    toolLimit = TOOLS_PAGE_SIZE
  })

  $effect(() => {
    toolFilter
    toolLimit = TOOLS_PAGE_SIZE
  })
  function addMenu(e: MouseEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    menu = {
      pos: { x: r.left, y: r.bottom + 4 },
      items: available.map((s) => ({
        label: `${s.name} (${s.id})`,
        onchoose: () => { draft.grants.push({ server_id: s.id, access: 'ro', tool_ids: null }); draft.dirty = true },
      })),
    }
  }

  function remove(i: number) {
    if (draft.expanded === draft.grants[i].server_id) draft.expanded = ''
    draft.grants.splice(i, 1)
    draft.dirty = true
  }
  function toggleTool(gi: number, toolId: string, on: boolean) {
    const g = draft.grants[gi]
    const all = store.toolsOf(g.server_id)
    if (!g.tool_ids || g.tool_ids.length === 0) g.tool_ids = all.filter((x) => x.id !== toolId).map((x) => x.id)
    else if (on) { if (!g.tool_ids.includes(toolId)) g.tool_ids.push(toolId) }
    else g.tool_ids = g.tool_ids.filter((id) => id !== toolId)
    draft.dirty = true
  }
</script>

<div class="right">
  <Card>
    {#if !repo}
      <CardTitle title={t('ops.global-default')} subtitle={t('ops.global-default-detail')}>
        {#snippet right()}
          {#if store.scopes.enforce}
            <QuietStatus label={t('ops.isolation-enforced')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-strong)" />
          {:else}
            <QuietStatus label={t('ops.compat-mode')} dotColor="var(--sail-ink-faint)" textColor="var(--sail-ink-muted)" />
          {/if}
        {/snippet}
      </CardTitle>
    {:else}
      <CardTitle title={repo.name} subtitle={repo.remote_hint}>
        {#snippet right()}
          {#if primaryRepoPath(repo)}<Button size="sm">{t('ops.reveal-in-finder-arrow')}</Button>{/if}
          <Button variant="danger" size="sm" onclick={() => (store.deleteRepo = { id: repo.id, name: repo.name })}>{t('ops.remove-binding')}</Button>
        {/snippet}
      </CardTitle>
      {#if (repo.git_common_dirs?.length ?? 0) > 0 || (repo.root_paths?.length ?? 0) > 0}
        <SubtleCard>
          {#if (repo.git_common_dirs?.length ?? 0) > 0}<KeyValueRow key="CommonDir" value={repo.git_common_dirs!.join('\n')} mono />{/if}
          {#if (repo.root_paths?.length ?? 0) > 0}<KeyValueRow key={t('ops.workdir')} value={repo.root_paths!.join('\n')} mono />{/if}
        </SubtleCard>
      {/if}
    {/if}
  </Card>

  <FlushCard>
    <ListCardHeader title={key === '*' ? t('ops.global-default-services') : t('ops.repo-default-services')} {note}>
      {#snippet right()}
        <Button size="sm" disabled={available.length === 0 || draft.saving} onclick={addMenu}>{t('ops.add-service')}</Button>
        {#if key !== '*' && saved && !draft.dirty}
          <Button size="sm" disabled={draft.saving} onclick={() => store.restoreInherit(key)}>{t('ops.restore-inherit-global')}</Button>
        {/if}
        {#if draft.dirty}
          <Button size="sm" disabled={draft.saving} onclick={() => store.reset(key)}>{t('ops.reset')}</Button>
        {/if}
        <Button variant="primary" size="sm" disabled={!canSave || draft.saving} onclick={() => store.saveDraft(key)}>{draft.saving ? t('ops.saving') : t('ops.save')}</Button>
      {/snippet}
    </ListCardHeader>

    {#if grants.length === 0}
      <div class="nogrant"><span>{t('ops.no-services-granted')}</span></div>
    {:else}
      <div class="grant labels" aria-hidden="true">
        <span>{t('ops.trace-service')}</span>
        <span>{t('ops.repo-access-actual')}</span>
        <span>{t(key === '*' ? 'ops.global-default' : 'ops.repo-access-rule')}</span>
      </div>
      {#each grants as g, i (g.server_id)}
        {@const srv = serverById.get(g.server_id)}
        {@const name = srv?.name || g.server_id}
        {@const srvTools = store.toolsOf(g.server_id)}
        {@const expanded = draft.expanded === g.server_id}
        {@const rw = g.access.toLowerCase() === 'rw'}
        {@const active = effectiveByService.get(g.server_id)}
        {@const actual = active ? toolAccess(active, Boolean(srv?.enabled), srvTools) : undefined}
        {@const statusColor = actual?.writes ? 'var(--sail-warning-ink)' : 'var(--sail-ink-muted)'}
        <div class="grant" class:line={!(i === grants.length - 1 && !expanded)} data-service={g.server_id}>
          <div class="gl">
            <div class="gname">
              <span class="sname ellipsis" title={name}>{name}</span>
            </div>
            {#if name.toLowerCase() !== g.server_id.toLowerCase()}<span class="sid mono ellipsis" title={g.server_id}>{g.server_id}</span>{/if}
          </div>
          <div class="capability">
            <QuietStatus label={actual?.mode ?? t('ops.repo-access-pending')}
              dotColor={actual?.writes ? statusColor : 'var(--sail-ink-faint)'} textColor={statusColor} />
            <small title={actual?.detail ?? t('ops.repo-access-save-to-apply')}>{actual?.detail ?? t('ops.repo-access-save-to-apply')}</small>
          </div>
          <div class="gr">
            {#if inherited}
              <span class="inherited">{rw ? t('ops.read-write') : t('ops.read-only')}</span>
            {:else}
              <Button size="sm" onclick={() => (draft.expanded = expanded ? '' : g.server_id)}>
                <span class="tnum">{(g.tool_ids?.length ?? 0) > 0 ? t('ops.tool-subset-count', g.tool_ids!.length, srvTools.length) : t('ops.all-tools-count', srvTools.length)}</span>
              </Button>
              <Segmented
                size="sm"
                options={[t('ops.read-only'), t('ops.read-write')]}
                value={rw ? 1 : 0}
                label={t('ops.access-mode-for', name)}
                onchange={(v) => { g.access = v === 1 ? 'rw' : 'ro'; draft.dirty = true }}
              />
              <Button size="sm" disabled={draft.saving} onclick={() => remove(i)}>{t('ops.remove')}</Button>
            {/if}
          </div>
        </div>

        {#if expanded && !inherited}
          {@const selectedIds = g.tool_ids?.length ? new Set(g.tool_ids) : null}
          {@const fq = toolFilter.trim().toLowerCase()}
          {@const matchedTools = fq ? srvTools.filter((tool) => `${tool.name} ${tool.id} ${tool.description}`.toLowerCase().includes(fq)) : srvTools}
          {@const shownTools = matchedTools.length > toolLimit ? matchedTools.slice(0, toolLimit) : matchedTools}
          {@const remainingTools = matchedTools.length - shownTools.length}
          <div class="drawer" class:line={i !== grants.length - 1}>
            {#if srv?.description.trim()}<DescSummary raw={srv.description} />{/if}
            <div class="dtop">
              <span class="mode">{(g.tool_ids?.length ?? 0) > 0 ? t('ops.only-selected-tools-open', g.tool_ids!.length) : t('ops.service-all-tools-open')}</span>
              <div class="dact">
                {#if (g.tool_ids?.length ?? 0) > 0}
                  <Button size="sm" onclick={() => { g.tool_ids = null; draft.dirty = true }}>{t('ops.restore-all-tools')}</Button>
                {/if}
                {#if srvTools.length > 0}
                  <Button size="sm" onclick={() => { g.tool_ids = srvTools.filter((x) => x.read_only).map((x) => x.id); draft.dirty = true }}>{t('ops.select-read-only-tools')}</Button>
                {/if}
              </div>
            </div>
            {#if srvTools.length > TOOLS_PAGE_SIZE}
              <div class="dsearch"><SearchField bind:value={toolFilter} placeholder={t('services.tools.search')} /></div>
            {/if}
            {#if srvTools.length === 0}
              <span class="notools">{t('ops.service-has-no-tools')}</span>
            {:else if matchedTools.length === 0}
              <span class="notools">{t('services.tools.no_match')}</span>
            {:else}
              {#each shownTools as tool, ti (tool.id)}
                <div class="tool" class:line={ti < shownTools.length - 1}>
                  <div class="tl">
                    <Checkbox checked={!selectedIds || selectedIds.has(tool.id)} label={tool.name} onchange={(v) => toggleTool(i, tool.id, v)} />
                    <span class="tname mono">{tool.name}</span>
                    <DescSummary raw={tool.description} />
                  </div>
                  {#if !tool.read_only}
                    <div class="tr">
                      {#if !rw}<span class="blocked">{t('ops.read-only-blocked')}</span>{/if}
                      <Badge tone="warning" label="RW" />
                    </div>
                  {/if}
                </div>
              {/each}
              {#if remainingTools > 0}
                <div class="dmore">
                  <Button size="sm" onclick={() => (toolLimit += TOOLS_PAGE_SIZE)}>
                    {t('ops.load-more', Math.min(TOOLS_PAGE_SIZE, remainingTools))}
                  </Button>
                  <span class="dmeta tnum">{shownTools.length} / {matchedTools.length}</span>
                </div>
              {/if}
            {/if}
          </div>
        {/if}
      {/each}
    {/if}
  </FlushCard>
</div>
<Menu pos={menu?.pos ?? null} items={menu?.items ?? []} onclose={() => (menu = null)} />

<style>
  .right { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-5); container-type: inline-size; }
  .nogrant { display: flex; width: 100%; padding: var(--sail-space-5); font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .grant { display: grid; grid-template-columns: minmax(0, 1fr) minmax(124px, 0.85fr) 280px; align-items: center; width: 100%; padding: var(--sail-space-3) var(--sail-space-5); gap: var(--sail-space-3); }
  .grant.labels { padding-block: var(--sail-space-2); font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); background: var(--sail-bg-subtle); }
  .capability { display: grid; gap: 2px; min-width: 0; }
  .capability small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .inherited { color: var(--sail-ink-muted); font-size: var(--sail-text-xs); }
  @container (max-width: 580px) {
    .grant { grid-template-columns: minmax(0, 1fr) minmax(114px, 0.85fr); }
    .grant.labels > :last-child { display: none; }
    .gr { grid-column: 1 / -1; flex-wrap: wrap; }
  }
  .grant.line, .drawer.line { border-bottom: 1px solid var(--sail-divider); }
  .gl { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .gname { display: flex; align-items: center; gap: var(--sail-space-2); }
  .sname { min-width: 0; font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; }
  .sid { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; }
  .gr { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sail-space-2); }

  .drawer { display: flex; flex-direction: column; width: 100%; padding: var(--sail-space-3) var(--sail-space-5); gap: var(--sail-space-2); background: var(--sail-bg-subtle); }
  .dtop { display: flex; align-items: center; justify-content: space-between; gap: var(--sail-space-2); width: 100%; }
  .mode { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); }
  .dact { display: flex; align-items: center; gap: var(--sail-space-1_5); }
  .notools { font-size: var(--sail-text-xs); color: var(--sail-ink-faint); }
  .tool { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-1_5) 0; gap: var(--sail-space-3); }
  .tool.line { border-bottom: 1px solid var(--sail-divider); }
  .tl { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: var(--sail-space-2); }
  .tname { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; }
  .tr { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-1_5); }
  .blocked { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; }
  .dsearch { max-width: 280px; }
  .dmore { display: flex; align-items: center; justify-content: center; gap: var(--sail-space-3); padding-top: var(--sail-space-1_5); border-top: 1px solid var(--sail-divider); }
  .dmeta { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
</style>
