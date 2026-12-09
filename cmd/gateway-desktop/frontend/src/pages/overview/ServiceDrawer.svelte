<script lang="ts">
  // renderOverviewServiceDrawer (drawers.go).
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { AlertBox, Badge, Button, DescriptionDetail, KeyValueRow, StatusDot, SubtleCard } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import DrawerShell from './DrawerShell.svelte'
  import { serviceProtocolTag } from '../services/list/format'
  import type { ServiceRow } from './model'
  import { ov } from './state.svelte'

  let { row }: { row: ServiceRow } = $props()
  const srv = $derived(row.server)
  const r = $derived(row.readiness)
  const openTools = $derived(row.tools.filter(tool => tool.enabled).length)
  const shown = $derived(row.tools.slice(0, 8))

  function manage() {
    ov.drawerOpen = false
    route.go(`/app/services/${srv.id}`)
  }
</script>

<DrawerShell>
  {#snippet header()}
    <StatusDot color={r.dotColor} />
    <span class="h">{srv.name}</span>
  {/snippet}

  {#snippet body()}
    {#if r.alertTitle || r.alertDetail}<AlertBox tone={r.alertTone} title={r.alertTitle} detail={r.alertDetail} />{/if}

    <SubtleCard>
      <KeyValueRow key={t('common.protocol')} value={serviceProtocolTag(srv)} />
      <KeyValueRow key={t('overview.drawer.current_status')} value={r.statusLabel} />
      <KeyValueRow key={t('overview.drawer.enable_switch')} value={srv.enabled ? t('common.enabled') : t('common.disabled')} />
      {#if r.checkLabel}<KeyValueRow key={t('common.last_check')} value={r.checkLabel} mono />{/if}
      <KeyValueRow key={t('overview.drawer.open_tools')} value={`${openTools}/${row.tools.length}`} mono />
    </SubtleCard>

    <DescriptionDetail raw={srv.description ?? ''} />

    <div class="tools">
      <span class="tl">{t('overview.drawer.tools')}</span>
      {#if row.tools.length === 0}
        <span class="none">{t('overview.drawer.no_tools')}</span>
      {:else}
        <div class="tool-list">
          {#each shown as tool, i (tool.id)}
            <div class="trow" class:last={i === shown.length - 1}>
              <span class="tname mono">{tool.name}</span>
              {#if !tool.read_only}<Badge tone="warning" label={t('overview.badge.write')} />{/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {/snippet}

  {#snippet actions()}
    <Button size="sm" onclick={manage}>{t('overview.drawer.manage_service')}<Icon name="arrowUpRight" size={12} /></Button>
  {/snippet}
</DrawerShell>

<style>
  .h { font-size: var(--sail-text-md); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tools { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-2); }
  .tl { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); }
  .none { font-size: var(--sail-text-xs); color: var(--sail-ink-faint); }
  .tool-list { display: flex; flex-direction: column; width: 100%; border-radius: var(--sail-radius-md); border: 1px solid var(--sail-divider); background: var(--sail-bg-subtle); overflow: hidden; }
  .trow { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-2) var(--sail-space-3); gap: var(--sail-space-2); border-bottom: 1px solid var(--sail-divider); }
  .trow.last { border-bottom: 0; }
  .tname { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
