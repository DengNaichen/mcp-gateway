<script lang="ts">
  // renderDemoServicesCard: collapsible card listing the built-in demo services.
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { Button, Card, DescSummary } from '@mcp-gateway/ui/sail'
  import type { Server, Tool } from '$data/types'
  import { serverTargetText } from './format'
  import { ls } from './model.svelte'

  let { demoServers, toolsByServer }: { demoServers: Server[]; toolsByServer: Record<string, Tool[]> } = $props()
</script>

<Card>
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
</Card>

<style>
  .trigger {
    display: flex;
    align-items: center;
    align-self: flex-start;
    gap: var(--sail-space-1_5);
    padding: 2px var(--sail-space-1);
    margin: -2px calc(-1 * var(--sail-space-1));
    border: 0;
    border-radius: var(--sail-radius-xs);
    background: transparent;
    color: var(--sail-ink-strong);
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .trigger:hover { background: var(--sail-bg-hover); }
  .trigger:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .label { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-semibold); }
  .chev { display: inline-flex; color: var(--sail-ink-muted); transition: transform var(--sail-duration-fast) var(--sail-ease); }
  .chev.open { transform: rotate(90deg); }
  .panel { display: flex; flex-direction: column; width: 100%; border-top: 1px solid var(--sail-divider); }
  .drow { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-3) 0; gap: var(--sail-space-3); }
  .drow.divider { border-bottom: 1px solid var(--sail-divider); }
  .info { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 2px; }
  .line1 { display: flex; align-items: center; gap: var(--sail-space-2); }
  .name { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; }
  .cnt { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); }
</style>
