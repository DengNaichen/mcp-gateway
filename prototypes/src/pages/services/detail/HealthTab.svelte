<script lang="ts">
  // renderServiceMaintenanceTab (services/services_maintenance.go): health card,
  // auto-maintenance policy card, maintenance runs list.
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { maintenance, type MaintenanceRun } from '$lib/mock/maintenance'
  import {
    AlertBox, Badge, Button, Card, CardTitle, EmptyState, FlushCard, ListCardHeader, QuietStatus, Segmented,
  } from '$lib/sail'
  import { formatTime, protocolTag, runStatusLabel } from './model'
  import { actions, type View } from './store.svelte'
  import type { Busy } from './busy'
  import Input from './Input.svelte'
  import Check from './Check.svelte'

  let { v, busy, onprobe }: { v: View; busy: Busy; onprobe: () => void } = $props()

  const s = $derived(v.server)
  const ov = $derived(maintenance(scenario()))
  let loading = $state(true)
  let loaded = $state(false)
  let maintBusy = $state(false)
  let error = $state('')

  // First open loads the overview (loadMaintenanceOverview).
  $effect(() => {
    const id = setTimeout(() => { loading = false; loaded = true }, 350)
    return () => clearTimeout(id)
  })
  function refresh() {
    loading = true
    setTimeout(() => (loading = false), 450)
  }

  // hydrateMaintSource
  const src = $derived((ov.sources ?? []).find((x) => x.server_id === s.id))
  let formatIdx = $state(0)
  let files = $state('')
  let urls = $state('')
  let ops = $state('')
  let instructions = $state('')
  let interval = $state('60')
  let timeout = $state('900')
  let enabled = $state(false)
  let autoPublish = $state(true)
  $effect.pre(() => {
    const f = src
    formatIdx = f?.format === 'pi' ? 1 : 0
    files = (f?.files ?? []).join('\n')
    urls = (f?.urls ?? []).join('\n')
    ops = (f?.operation_ids ?? []).join(', ')
    instructions = f?.instructions ?? ''
    interval = String(f && f.interval_minutes > 0 ? f.interval_minutes : 60)
    timeout = String(f && f.timeout_seconds > 0 ? f.timeout_seconds : 900)
    enabled = f?.enabled ?? false
    autoPublish = f?.auto_publish ?? true
  })

  const runtime = $derived(ov.runtime as unknown as { available?: boolean; command?: string; execution?: { mode?: string } } | null)
  const execMode = $derived(runtime?.execution?.mode || 'local')
  const runs = $derived<MaintenanceRun[]>([...actions.extraRuns(v.key), ...(ov.runs ?? []).filter((r) => r.server_id === s.id)])
  const r = $derived(v.readiness)
  const check = $derived(v.check)
  const modeOpt0 = $derived(t(s.kind === 'http' ? 'services.maint.mode_openapi' : 'services.maint.mode_native'))

  function saveConfig(runNow: boolean, force: boolean) {
    if (maintBusy) return
    error = ''
    maintBusy = true
    const snapshotKey = v.key
    setTimeout(() => {
      if (runNow) {
        actions.addRun(snapshotKey, {
          id: `run-local-${Date.now()}`, server_id: s.id, status: 'queued', stage: 'queued', force, baseline: '', events: [],
          created_at: new Date().toISOString(),
          acceptance: { configured: false, passed: false, missing_coverage: [], results: [] },
          before: [], tools: [], provenance: { documents: {} }, review: { reasons: [], required: false },
          server: s, source: src ?? ({} as never), trigger: { kind: 'manual' },
        })
      }
      maintBusy = false
      toast(t(runNow ? 'services.toast.maint_saved_run' : 'services.toast.maint_saved'))
    }, 500)
  }

  function runAction(run: MaintenanceRun, status: string, msgKey: string) {
    if (maintBusy) return
    maintBusy = true
    setTimeout(() => {
      actions.setRunStatus(run.id, status)
      maintBusy = false
      toast(t(msgKey))
    }, 450)
  }
</script>

<Card>
  <CardTitle title={t('services.health.title')}>
    {#snippet right()}
      <Button size="sm" disabled={loading} onclick={refresh}>{loading ? t('common.loading') : t('common.refresh')}</Button>
      <Button size="sm" disabled={busy.conn} onclick={onprobe}>{t('services.health.probe_now')}</Button>
    {/snippet}
  </CardTitle>

  <div class="panels">
    <div class="panel">
      <span class="pt">{t('services.health.panel_title')}</span>
      <div class="line">
        {#if r.badgeLabel}
          <Badge dot tone={r.badgeTone} label={r.badgeLabel} />
        {:else}
          <QuietStatus label={r.statusLabel} dotColor={r.dotColor} textColor="var(--sail-ink-strong)" />
        {/if}
        {#if check}
          <span class="muted">{t('services.health.last_check_at', formatTime(check.checked_at))}</span>
        {:else}
          <span class="muted">{t('services.health.no_history')}</span>
        {/if}
      </div>
      {#if r.alertTitle}
        <span class="body">{r.alertTitle}</span>
      {:else if check?.message}
        <span class="body">{check.message}</span>
      {/if}
      {#if check?.detail}<span class="detail">{check.detail}</span>{/if}
    </div>

    <div class="panel">
      <span class="pt">{t('services.health.runtime')}</span>
      {#if !loaded}
        <span class="muted">{t('common.reading')}</span>
      {:else}
        {#if runtime?.available}
          <QuietStatus label={t('services.health.pi_ready', runtime.command ?? '')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-strong)" />
        {:else}
          <QuietStatus label={t('services.health.deterministic')} dotColor="var(--sail-ink-faint)" textColor="var(--sail-ink-body)" />
        {/if}
        <span class="muted">{execMode} · {protocolTag(s)}</span>
      {/if}
    </div>
  </div>
</Card>

{#if error}<AlertBox tone="danger" title={t('services.health.error_title')} detail={error} />{/if}

<Card>
  <CardTitle title={t('services.maint.policy_title')} />

  <div class="mode">
    <span class="fl">{t('services.maint.mode')}</span>
    <Segmented options={[modeOpt0, t('services.maint.mode_pi')]} bind:value={formatIdx} />
  </div>

  <div class="f">
    <span class="fl s12">{t('services.maint.filter')}</span>
    <Input mono placeholder={t('services.maint.filter_placeholder')} bind:value={ops} />
  </div>

  {#if s.kind === 'http' || formatIdx === 1}
    <div class="two">
      <div class="f g"><span class="fl s12">{t('services.maint.spec_path')}</span><Input mono size={12} height={72} bind:value={files} /></div>
      <div class="f g"><span class="fl s12">{t('services.maint.spec_url')}</span><Input mono size={12} height={72} bind:value={urls} /></div>
    </div>
  {/if}

  {#if formatIdx === 1}
    <div class="f"><span class="fl s12">{t('services.maint.prompt')}</span><Input height={72} bind:value={instructions} /></div>
  {/if}

  <div class="two">
    <div class="f g"><span class="fl s12">{t('services.maint.period')}</span><Input mono bind:value={interval} /></div>
    <div class="f g"><span class="fl s12">{t('services.maint.timeout')}</span><Input mono bind:value={timeout} /></div>
  </div>

  <div class="checks">
    <Check bind:checked={enabled} label={t('services.maint.schedule')} />
    <Check bind:checked={autoPublish} label={t('services.maint.auto_publish')} />
  </div>

  <div class="foot">
    <Button disabled={maintBusy} onclick={() => saveConfig(false, false)}>{t('services.maint.save_policy')}</Button>
    <Button disabled={maintBusy} onclick={() => saveConfig(true, true)}>{t('services.maint.force_run')}</Button>
    <Button variant="primary" disabled={maintBusy} onclick={() => saveConfig(true, false)}>{t('services.maint.save_and_run')}</Button>
  </div>
</Card>

<FlushCard>
  <ListCardHeader title={t('services.maint.runs_title')} note={t('services.maint.runs_count', runs.length)} />
  {#if runs.length === 0}
    <div class="empty"><EmptyState title={t('services.maint.runs_empty')} /></div>
  {:else}
    {#each runs as run, idx (run.id)}
      {@const status = actions.runStatus(run.id, run.status)}
      {@const summary = run.error || run.summary}
      <div class="run" class:last={idx === runs.length - 1}>
        <div class="rmain">
          <div class="rtop">
            {#if status === 'failed' || status === 'interrupted'}
              <Badge tone="danger" label={runStatusLabel(status)} />
            {:else if status === 'ready'}
              <Badge tone="warning" label={runStatusLabel(status)} />
            {:else if status === 'published' || status === 'no_change'}
              <QuietStatus label={runStatusLabel(status)} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-strong)" />
            {:else}
              <QuietStatus label={runStatusLabel(status)} dotColor="var(--sail-ink-faint)" textColor="var(--sail-ink-muted)" />
            {/if}
            <span class="stage">{run.stage}</span>
          </div>
          {#if summary}<span class="sum">{summary}</span>{/if}
        </div>
        <div class="ract">
          <span class="time tnum">{formatTime(run.created_at)}</span>
          {#if status === 'ready' && run.acceptance.passed}
            <Button variant="primary" size="sm" disabled={maintBusy} onclick={() => runAction(run, 'published', 'services.toast.published')}>{t('services.maint.publish')}</Button>
          {/if}
          {#if status === 'published'}
            <Button size="sm" disabled={maintBusy} onclick={() => runAction(run, 'rolled_back', 'services.toast.rolled_back')}>{t('services.maint.rollback')}</Button>
          {/if}
          {#if status === 'queued' || status === 'running'}
            <Button size="sm" disabled={maintBusy} onclick={() => runAction(run, 'cancelled', 'services.toast.cancelled')}>{t('common.cancel')}</Button>
          {/if}
        </div>
      </div>
    {/each}
  {/if}
</FlushCard>

<style>
  .panels { display: flex; width: 100%; gap: 14px; }
  .panel { display: flex; flex-direction: column; flex: 1 1 0; min-width: 220px; padding: 14px 16px; gap: 8px; border-radius: 8px; background: var(--sail-bg-subtle); }
  .pt { font-size: 11.5px; font-weight: 600; color: var(--sail-ink-muted); }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .muted { font-size: 12px; color: var(--sail-ink-muted); }
  .body { font-size: 12.5px; color: var(--sail-ink-body); }
  .detail { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 11.5px; color: var(--sail-danger-ink); user-select: text; overflow-wrap: anywhere; }
  .mode { display: flex; align-items: center; width: 100%; gap: 12px; }
  .f { display: flex; flex-direction: column; width: 100%; min-width: 0; gap: 5px; }
  .f.g { flex: 1 1 0; }
  .two { display: flex; width: 100%; gap: 14px; }
  .fl { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-body); }
  .fl.s12 { font-size: 12px; }
  .checks { display: flex; flex-wrap: wrap; width: 100%; gap: 16px; }
  .foot { display: flex; align-items: center; justify-content: flex-end; width: 100%; padding-top: 6px; gap: 8px; }
  .empty { padding: 20px; }
  .run { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 13px 20px; gap: 14px; border-bottom: 1px solid var(--sail-divider); }
  .run.last { border-bottom: 0; }
  .rmain { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 4px; }
  .rtop { display: flex; align-items: center; gap: 8px; }
  .stage { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 11.5px; color: var(--sail-ink-muted); }
  .sum { font-size: 12.5px; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ract { display: flex; align-items: center; flex-shrink: 0; gap: 10px; }
  .time { font-size: 11.5px; color: var(--sail-ink-faint); }
</style>
