<script lang="ts">
  // renderClientRow: legacy global-MCP list used when the plugin manager is unavailable.
  import { t } from '$lib/i18n'
  import type { ClientConfigStatus } from '$lib/mock/clients'
  import { Button } from '$lib/sail'
  import Identity from './Identity.svelte'
  import OverflowMenu from './OverflowMenu.svelte'

  let { row, busy, divider, onconfig, onhook, oninspect }: {
    row: ClientConfigStatus; busy: boolean; divider: boolean
    onconfig: (action: 'write' | 'update' | 'revoke') => void; onhook: () => void; oninspect: () => void
  } = $props()
</script>

<div class="line" class:divider>
  <Identity id={row.id} name={row.name} path={row.path} />
  <div class="actions">
    <span class="tip" title={t('ops.view-copy-hook-snippet-for', row.name)}><Button size="sm" onclick={onhook}>{t('ops.hook-config')}</Button></span>
    {#if row.can_update}
      <Button size="sm" disabled={busy} onclick={() => onconfig('update')}>{t('ops.update-config')}</Button>
    {:else if row.can_write}
      <Button size="sm" disabled={busy} onclick={() => onconfig('write')}>{t('ops.write-config')}</Button>
    {:else if row.can_revoke}
      <span class="done" title={t('ops.config-up-to-date')}>{t('ops.configured-check')}</span>
    {:else}
      <span class="tip" title={row.detail || undefined}><Button size="sm" disabled={busy} onclick={oninspect}>{t('ops.inspect-config')}</Button></span>
    {/if}
    {#if row.can_revoke}
      <OverflowMenu
        label={t('ops.more-actions-for', row.name)}
        disabled={busy}
        items={[
          { label: t('ops.view-hook-config'), onselect: onhook },
          { label: t('ops.revoke-config'), onselect: () => onconfig('revoke') },
        ]}
      />
    {/if}
  </div>
</div>

<style>
  .line { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 14px 18px; gap: 12px; }
  .line.divider { border-top: 1px solid var(--sail-border); }
  .actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
  .tip { display: inline-flex; }
  .done { font-size: 12px; color: var(--sail-ink-muted); }
</style>
