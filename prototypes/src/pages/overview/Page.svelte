<script lang="ts">
  // Overview: port of cmd/gateway-desktop/internal/overview (overview.go, metrics.go, activity.go, drawers.go, approvals.go).
  import type { PageProps } from '../index'
  import { t } from '$lib/i18n'
  import { route } from '$lib/router.svelte'
  import Icon from '$lib/Icon.svelte'
  import { scenario } from '$lib/mock/scenario.svelte'
  import { approvals as approvalsOf, events as eventsOf, mockNow, pulse as pulseOf } from '$lib/mock/events'
  import { settingsState } from '$lib/mock/settings'
  import { Button, SectionHeader } from '$lib/sail'
  import '$lib/sail/sail.css'
  import { APPROVAL_PENDING } from '../logs/parse'
  import { logsState } from '../logs/state.svelte'
  import { requestAddService } from '../services/add/state.svelte'
  import ApprovalStrip from './ApprovalStrip.svelte'
  import KpiGrid from './KpiGrid.svelte'
  import LogDrawer from './LogDrawer.svelte'
  import { buildSnapshot } from './model'
  import PulseCard from './PulseCard.svelte'
  import RecentCard from './RecentCard.svelte'
  import RightCard from './RightCard.svelte'
  import ServiceDrawer from './ServiceDrawer.svelte'
  import SetupBanner from './SetupBanner.svelte'
  import { ov } from './state.svelte'
  import ToolDrawer from './ToolDrawer.svelte'

  let { path: _path }: PageProps = $props()

  const s = $derived(scenario())
  const snap = $derived(buildSnapshot(s))
  const events = $derived(eventsOf(s))
  const buckets = $derived(pulseOf(s))
  // PendingApprovals: pending, newest first; decisions made in the audit log apply here too.
  const pending = $derived(
    approvalsOf(s)
      .filter((a) => a.status === APPROVAL_PENDING && !logsState.decided[a.id])
      .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)),
  )
  const maxTools = $derived(settingsState(s).profiles.find((p) => p.active)?.max_tools ?? 6)
  const showBanner = $derived(!ov.bannerDismissed && (!snap.toolsReady || !snap.hasAgentRequest))

  // renderOverviewDrawer: resolve the target; a missing one closes the drawer.
  const logTarget = $derived(ov.drawerType === 'log' ? events.find((e) => e.id === ov.drawerId) : undefined)
  const serviceTarget = $derived(ov.drawerType === 'service' ? snap.realServers.find((r) => r.server.id === ov.drawerId) : undefined)
  const toolTarget = $derived(ov.drawerType === 'tool' ? snap.toolByID.get(ov.drawerId) : undefined)
  const toolServerName = $derived(
    toolTarget ? (snap.realServers.find((r) => r.server.id === toolTarget.server_id)?.server.name ?? toolTarget.server_id) : '',
  )
  $effect(() => {
    if (ov.drawerOpen && !logTarget && !serviceTarget && !toolTarget) ov.drawerOpen = false
  })

  function addService() {
    requestAddService()
    route.go('/app/services')
  }
</script>

<div class="page">
  <SectionHeader title={t('overview.header')}>
    {#snippet right()}
      <Button onclick={() => route.go('/app/playground')}><Icon name="waypoints" size={13.5} />{t('overview.action.sandbox')}</Button>
      <Button variant="primary" onclick={addService}>
        <svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14" /><path d="M12 5v14" /></svg>
        {t('overview.action.add_service')}
      </Button>
    {/snippet}
  </SectionHeader>

  <ApprovalStrip {pending} now={mockNow} />

  {#if showBanner}<SetupBanner toolsReady={snap.toolsReady} realServerCount={snap.realServers.length} />{/if}

  <KpiGrid {snap} {maxTools} />

  <PulseCard {buckets} />

  <div class="split">
    <div class="cell"><RecentCard {events} toolByID={snap.toolByID} /></div>
    <div class="cell"><RightCard {snap} /></div>
  </div>
</div>

{#if ov.drawerOpen}
  {#if logTarget}
    <LogDrawer ev={logTarget} toolByID={snap.toolByID} />
  {:else if serviceTarget}
    <ServiceDrawer row={serviceTarget} />
  {:else if toolTarget}
    <ToolDrawer tool={toolTarget} serverName={toolServerName} hits={snap.telemetry.toolHitCounts[toolTarget.id] ?? 0} />
  {/if}
{/if}

{#if ov.toast}<div class="toast sail-modal-surface" role="status">{ov.toast}</div>{/if}

<style>
  .page { display: flex; flex-direction: column; gap: 24px; width: 100%; }
  .split { display: grid; grid-template-columns: minmax(0, 1.35fr) minmax(300px, 1fr); gap: 20px; align-items: stretch; width: 100%; }
  .cell { display: flex; min-width: 0; }
  .cell > :global(div) { flex: 1 1 auto; }
  .toast { position: fixed; right: 24px; bottom: 56px; z-index: 200; max-width: 420px; padding: 10px 14px; font-size: 12.5px; color: var(--sail-ink-strong); }
</style>
