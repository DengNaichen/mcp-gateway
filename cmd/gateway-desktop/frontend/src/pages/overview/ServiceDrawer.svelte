<script lang="ts">
  // renderOverviewServiceDrawer (drawers.go).
  import { t } from '$lib/i18n'
  import { route } from '$lib/router.svelte'
  import Icon from '$lib/Icon.svelte'
  import { AlertBox, Badge, Button, DescriptionDetail, FlushCard, KeyValueRow, StatusDot, SubtleCard } from '$lib/sail'
  import '$lib/sail/sail.css'
  import DrawerShell from './DrawerShell.svelte'
  import { countTools, protocolLabel } from './logic'
  import type { ServiceRow } from './model'
  import { ov } from './state.svelte'

  let { row }: { row: ServiceRow } = $props()
  const srv = $derived(row.server)
  const r = $derived(row.readiness)
  const c = $derived(countTools(row.tools))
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
      <KeyValueRow key={t('common.protocol')} value={protocolLabel(srv)} />
      <KeyValueRow key={t('overview.drawer.current_status')} value={r.statusLabel} />
      <KeyValueRow key={t('overview.drawer.enable_switch')} value={srv.enabled ? t('common.enabled') : t('common.disabled')} />
      {#if r.checkLabel}<KeyValueRow key={t('common.last_check')} value={r.checkLabel} mono />{/if}
      <KeyValueRow key={t('overview.drawer.open_tools')} value={`${c.open}/${c.total}`} mono />
    </SubtleCard>

    <DescriptionDetail raw={srv.description ?? ''} />

    <div class="tools">
      <span class="tl">{t('overview.drawer.tools')}</span>
      {#if row.tools.length === 0}
        <span class="none">{t('overview.drawer.no_tools')}</span>
      {:else}
        <FlushCard>
          {#each shown as tool, i (tool.id)}
            <div class="trow" class:last={i === shown.length - 1}>
              <span class="tname mono">{tool.name}</span>
              {#if !tool.read_only}<Badge tone="warning" label={t('overview.badge.write')} />{/if}
            </div>
          {/each}
        </FlushCard>
      {/if}
    </div>
  {/snippet}

  {#snippet actions()}
    <Button onclick={manage}>{t('overview.drawer.manage_service')}<Icon name="arrowUpRight" size={12} /></Button>
  {/snippet}
</DrawerShell>

<style>
  .h { font-size: 14px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tools { display: flex; flex-direction: column; width: 100%; gap: 8px; }
  .tl { font-size: 12px; font-weight: 600; color: var(--sail-ink-muted); }
  .none { font-size: 12.5px; color: var(--sail-ink-faint); }
  .trow { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 10px 14px; gap: 10px; border-bottom: 1px solid var(--sail-divider); box-sizing: border-box; }
  .trow.last { border-bottom: 0; }
  .tname { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-strong); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
