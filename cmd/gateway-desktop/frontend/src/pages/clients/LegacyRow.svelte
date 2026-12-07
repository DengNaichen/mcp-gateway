<script lang="ts">
  // renderClientRow: legacy global-MCP list used when the plugin manager is unavailable.
  import { t } from '@mcp-gateway/ui/core/i18n'
  import type { ClientConfigStatus } from '$data/clients'
  import { Button } from '@mcp-gateway/ui/sail'
  import Identity from './Identity.svelte'
  import OverflowMenu from './OverflowMenu.svelte'

  let { row, busyKey, divider, onconfig, onhook, oninspect }: {
    row: ClientConfigStatus; busyKey: string; divider: boolean
    onconfig: (action: 'write' | 'update' | 'revoke') => void; onhook: () => void; oninspect: () => void
  } = $props()
  const rowBusy = $derived(busyKey.startsWith(`config:${row.id}:`))
</script>

<div class="line" class:divider>
  <Identity id={row.id} name={row.name} path={row.path} />
  <div class="actions">
    <span class="tip" title={t('ops.view-copy-hook-snippet-for', row.name)}><Button size="sm" onclick={onhook}>{t('ops.hook-config')}</Button></span>
    {#if row.can_update}
      <Button size="sm" loading={busyKey === `config:${row.id}:update`} onclick={() => onconfig('update')}>{t('ops.update-config')}</Button>
    {:else if row.can_write}
      <Button size="sm" loading={busyKey === `config:${row.id}:write`} onclick={() => onconfig('write')}>{t('ops.write-config')}</Button>
    {:else if row.can_revoke}
      <span class="done" title={t('ops.config-up-to-date')}>{t('ops.configured-check')}</span>
    {:else}
      <span class="tip" title={row.detail || undefined}><Button size="sm" disabled={rowBusy} onclick={oninspect}>{t('ops.view-reason')}</Button></span>
    {/if}
    {#if row.can_revoke}
      <OverflowMenu
        label={t('ops.more-actions-for', row.name)}
        disabled={rowBusy}
        items={[
          { label: t('ops.view-hook-config'), onselect: onhook },
          { separator: true },
          { label: t('ops.revoke-config'), danger: true, onselect: () => onconfig('revoke') },
        ]}
      />
    {/if}
  </div>
</div>

<style>
  .line { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-4) var(--sail-space-5); gap: var(--sail-space-3); }
  .line.divider { border-top: 1px solid var(--sail-divider); }
  .actions { display: flex; align-items: center; gap: var(--sail-space-2); flex-shrink: 0; }
  .tip { display: inline-flex; }
  .done { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
</style>
