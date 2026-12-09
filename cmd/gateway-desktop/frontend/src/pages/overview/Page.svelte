<script lang="ts">

  import type { PageProps } from '../index'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { openPlayground } from '../playground/state.svelte'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { scenario } from '$data/scenario.svelte'
  import { approvals as approvalsOf, events as eventsOf, activityTime, pulse as pulseOf } from '$data/events'
  import { servers as serversOf } from '$data/services'
  import { settingsSession } from '../settings/state.svelte'
  import { untrack } from 'svelte'
  import { Button, SectionHeader } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { APPROVAL_PENDING } from '../logs/parse'
  import { logsState } from '../logs/state.svelte'
  import { requestAddService } from '../services/add/state.svelte'
  import { KpiGrid, SetupBanner } from '@mcp-gateway/ui/views/overview'
  import { computeUsageBreakdown } from './aggregation'
  import ApprovalStrip from './ApprovalStrip.svelte'
  import CapabilityCard from './CapabilityCard.svelte'
  import LogDrawer from './LogDrawer.svelte'
  import { buildSnapshot } from './model'
  import ServiceDrawer from './ServiceDrawer.svelte'
  import { ov } from './state.svelte'
  import ToolDrawer from './ToolDrawer.svelte'
  import TrendCard from './TrendCard.svelte'

  let { path: _path }: PageProps = $props()

  const s = $derived(scenario())
  const snap = $derived(buildSnapshot(s))
  const events = $derived(eventsOf(s))
  const buckets = $derived(pulseOf(s))
  const allServers = $derived(serversOf(s))
  const breakdown = $derived(computeUsageBreakdown(events, snap.toolByID, allServers, buckets))
  // PendingApprovals: pending, newest first; decisions made in the audit log apply here too.
  const pending = $derived(
    approvalsOf(s)
      .filter((a) => a.status === APPROVAL_PENDING && !logsState.decided[a.id])
      .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)),
  )
  const settings = $derived.by(() => {
    const sc = s
    return untrack(() => settingsSession(sc))
  })
  const maxTools = $derived(settings.profiles.find((p) => p.active)?.max_tools ?? 6)
  const showBanner = $derived(!ov.bannerDismissed && (!snap.toolsReady || !snap.hasAgentRequest))
  const isDayZero = $derived(snap.realServers.length === 0 && events.length === 0)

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
      <Button onclick={() => openPlayground()}><Icon name="waypoints" size={14} />{t('overview.action.sandbox')}</Button>
      <Button variant="primary" onclick={addService}>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14" /><path d="M12 5v14" /></svg>
        {t('overview.action.add_service')}
      </Button>
    {/snippet}
  </SectionHeader>

  <ApprovalStrip {pending} now={activityTime()} />

  {#if showBanner}<SetupBanner toolsReady={snap.toolsReady} actionLabel={snap.toolsReady ? t('nav.clients') : t(snap.realServers.length ? 'overview.banner.enable_tools' : 'overview.banner.connect_service')}
    onaction={() => snap.toolsReady ? route.go('/app/clients') : snap.realServers.length ? route.go('/app/services') : addService()}
    ondismiss={() => (ov.bannerDismissed = true)} />{/if}

  {#if !isDayZero}
    <KpiGrid telemetry={snap.telemetry} services={snap} serviceCount={snap.realServers.length} {maxTools} />

    <TrendCard
      {buckets}
      hosts={breakdown.trendHosts}
      services={breakdown.trendServices}
      hostBuckets={breakdown.hostBuckets}
      serviceBuckets={breakdown.serviceBuckets}
    />
  {/if}

  <CapabilityCard {snap} serviceTraffic={breakdown.allServices} />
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


<style>
  .page { display: flex; flex-direction: column; gap: var(--sail-space-6); width: 100%; }
</style>
