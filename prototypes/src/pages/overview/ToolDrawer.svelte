<script lang="ts">
  import { openServiceTool } from '../services/search'
  // renderOverviewToolDrawer (drawers.go).
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { openPlayground } from '../playground/state.svelte'
  import Icon from '$lib/Icon.svelte'
  import type { Tool } from '$lib/mock/types'
  import { Badge, Button, CodeBlock, DescriptionDetail } from '$lib/sail'
  import '$lib/sail/sail.css'
  import DrawerShell from './DrawerShell.svelte'
  import { ov } from './state.svelte'

  let { tool, serverName, hits }: { tool: Tool; serverName: string; hits: number } = $props()
  const stateStr = $derived(tool.enabled ? t('overview.tool.open') : t('overview.tool.disabled'))

  function sandbox() {
    ov.drawerOpen = false
    openPlayground(t('overview.tool.replay_with', tool.name))
  }
  function openTool() {
    ov.drawerOpen = false
    openServiceTool(tool)
  }
</script>

<DrawerShell>
  {#snippet header()}<span class="h">{t('overview.tool.title')}</span>{/snippet}

  {#snippet body()}
    <div class="titles">
      <div class="trow">
        <span class="tn mono">{tool.name}</span>
        {#if !tool.read_only}
          <Badge tone="warning" label={t('common.write_operation')} />
        {:else}
          <span class="ro">{t('overview.tool.read_only')}</span>
        {/if}
      </div>
      <span class="m">{t('overview.tool.meta', serverName, hits, stateStr)}</span>
    </div>

    <DescriptionDetail raw={tool.description} />

    <CodeBlock title="INPUT SCHEMA" code={JSON.stringify(tool.input_schema ?? {}, null, 2)} onCopied={() => toast(t('overview.tool.schema_copied'))} />
  {/snippet}

  {#snippet actions()}
    <Button size="sm" onclick={sandbox}>{t('overview.tool.sandbox')}</Button>
    <Button onclick={openTool}>{t('services.search.open_tool')}<Icon name="arrowUpRight" size={12} /></Button>
  {/snippet}
</DrawerShell>

<style>
  .h { font-size: 14px; font-weight: 600; color: var(--sail-ink-strong); }
  .titles { display: flex; flex-direction: column; width: 100%; gap: 4px; }
  .trow { display: flex; flex-wrap: wrap; align-items: center; width: 100%; gap: 8px; }
  .tn { font-size: 15px; font-weight: 600; color: var(--sail-ink-strong); overflow-wrap: anywhere; }
  .ro { font-size: 12px; color: var(--sail-ink-muted); }
  .m { font-size: 12px; color: var(--sail-ink-muted); font-variant-numeric: tabular-nums; }
</style>
