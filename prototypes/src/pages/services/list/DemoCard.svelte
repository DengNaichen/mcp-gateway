<script lang="ts">
  // renderDemoServicesCard: collapsible card listing the built-in demo services.
  import { route } from '$lib/router.svelte'
  import { t } from '$lib/i18n'
  import Icon from '$lib/Icon.svelte'
  import { Button, Card, DescSummary } from '$lib/sail'
  import type { Server, Tool } from '$lib/mock/types'
  import { serverTargetText } from './format'
  import { ls } from './model.svelte'

  let { demoServers, toolsByServer }: { demoServers: Server[]; toolsByServer: Record<string, Tool[]> } = $props()
</script>

<Card>
  <div>
    <button class="trigger" type="button" aria-expanded={ls.demoExpanded} onclick={() => (ls.demoExpanded = !ls.demoExpanded)}>
      <span class="chev" class:open={ls.demoExpanded}><Icon name="chevronRight" size={14} /></span>
      <span class="label">{t('services.demo.section', demoServers.length)}</span>
    </button>
    {#if ls.demoExpanded}
      <div class="panel">
        {#each demoServers as d, idx (d.id)}
          <div class="drow" class:divider={idx !== demoServers.length - 1}>
            <div class="info">
              <div class="line1">
                <span class="name">{d.name}</span>
                <span class="cnt tnum">{t('services.row.tool_count', (toolsByServer[d.id] ?? []).length)}</span>
              </div>
              <DescSummary raw={d.description ?? ''} emptyFallback={serverTargetText(d)} maxLines={1} />
            </div>
            <Button size="sm" onclick={() => route.go(`/app/services/${d.id}`)}>{t('services.row.view_tools')}</Button>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Card>

<style>
  .trigger { display: flex; align-items: center; gap: 6px; padding: 0; border: 0; background: transparent; color: var(--sail-ink-strong); }
  .label { font-size: 13.5px; font-weight: 600; }
  .chev { display: inline-flex; color: var(--sail-ink-muted); transition: transform 0.15s; }
  .chev.open { transform: rotate(90deg); }
  .panel { display: flex; flex-direction: column; width: 100%; padding-top: 6px; }
  .drow { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 11px 4px; gap: 12px; }
  .drow.divider { border-bottom: 1px solid var(--sail-divider); }
  .info { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 3px; }
  .line1 { display: flex; align-items: center; gap: 8px; }
  .name { font-size: 13.5px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; }
  .cnt { font-size: 11.5px; color: var(--sail-ink-faint); }
</style>
