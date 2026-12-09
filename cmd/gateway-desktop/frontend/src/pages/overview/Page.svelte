<script lang="ts">

  import type { PageProps } from '../index'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { openPlayground } from '../playground/state.svelte'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { scenario } from '$data/scenario.svelte'
  import { approvals as approvalsOf, events as eventsOf, pendingApprovals, pulse as pulseOf } from '$data/events'
  import { servers as serversOf } from '$data/services'
  import { maxTools } from '$data/settings'
  import { Button, KeyValueRow, SectionHeader } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { approvalStrip } from './approvals'
  import { logsState } from '../logs/state.svelte'
  import { requestAddService } from '../services/add/state.svelte'
  import { KpiGrid, SetupBanner } from '@mcp-gateway/ui/views/overview'
  import { breakdown } from './aggregation'
  import { hostLabel } from '../logs/parse'
  import DrawerShell from './DrawerShell.svelte'
  import ApprovalStrip from './ApprovalStrip.svelte'
  import CapabilityCard from './CapabilityCard.svelte'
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
  const names = $derived(new Map(allServers.map(server => [server.id, server.name])))
  const liveServices = $derived(new Set(snap.realServers.map(row => row.server.id)))
  const hosts = $derived(breakdown(buckets, 'hosts', hostLabel))
  const services = $derived(breakdown(buckets, 'services', id => names.get(id) || id || t('overview.service.unassigned')))
  const approval = $derived(approvalStrip(approvalsOf(s), pendingApprovals(s), logsState.decided))
  const showBanner = $derived(!ov.bannerDismissed && (!snap.toolsReady || !snap.hasAgentRequest))
  const isDayZero = $derived(snap.realServers.length === 0 && events.length === 0)

  // renderOverviewDrawer: resolve the target; a missing one closes the drawer.
  const serviceTarget = $derived(ov.drawerType === 'service' ? snap.realServers.find((r) => r.server.id === ov.drawerId) : undefined)
  const toolTarget = $derived(ov.drawerType === 'tool' ? snap.toolByID.get(ov.drawerId) : undefined)
  const history = $derived(ov.drawerType === 'history' ? snap.telemetry.topTools.find(tool => tool.id === ov.drawerId) : undefined)
  const toolServerName = $derived(
    toolTarget ? (snap.realServers.find((r) => r.server.id === toolTarget.server_id)?.server.name ?? toolTarget.server_id) : '',
  )
  $effect(() => {
    if (ov.drawerOpen && !history && !serviceTarget && !toolTarget) ov.drawerOpen = false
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

  <ApprovalStrip {...approval} />

  {#if showBanner}<SetupBanner toolsReady={snap.toolsReady} actionLabel={snap.toolsReady ? t('nav.clients') : t(snap.realServers.length ? 'overview.banner.enable_tools' : 'overview.banner.connect_service')}
    onaction={() => snap.toolsReady ? route.go('/app/clients') : snap.realServers.length ? route.go('/app/services') : addService()}
    ondismiss={() => (ov.bannerDismissed = true)} />{/if}

  {#if !isDayZero}
    <KpiGrid telemetry={snap.telemetry} services={snap} serviceCount={snap.realServers.length} maxTools={maxTools(s)} />

    <TrendCard
      {buckets}
      hosts={hosts.rows}
      services={services.rows}
      {liveServices}
      hostBuckets={hosts.stacked}
      serviceBuckets={services.stacked}
    />
  {/if}

  <CapabilityCard {snap} {liveServices} serviceTraffic={services.rows.filter(row => row.id)} />
</div>

{#if ov.drawerOpen}
  {#if history}
    <DrawerShell>
      {#snippet header()}{t('overview.tool.history')}{/snippet}
      {#snippet body()}
        <strong>{history.name || history.id}</strong>
        <KeyValueRow key="tool_id" value={history.id} mono />
        {#if history.server_id}<KeyValueRow key="service_id" value={history.server_id} mono />{/if}
        <KeyValueRow key={t('overview.tool.access')} value={history.access === 'write' ? t('overview.badge.write') : history.access === 'read' ? t('overview.tool.read_only') : t('overview.host.unknown')} />
        <KeyValueRow key={t('overview.tool.last_selected')} value={new Date(history.time).toLocaleString()} />
      {/snippet}
    </DrawerShell>
  {:else if serviceTarget}
    <ServiceDrawer row={serviceTarget} />
  {:else if toolTarget}
    <ToolDrawer tool={toolTarget} serverName={toolServerName} hits={snap.telemetry.toolHitCounts[toolTarget.id] ?? 0} />
  {/if}
{/if}


<style>
  .page { display: flex; flex-direction: column; gap: var(--sail-space-6); width: 100%; }
</style>
