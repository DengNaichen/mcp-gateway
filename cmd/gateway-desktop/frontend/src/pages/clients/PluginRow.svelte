<script lang="ts">
  // renderPluginRow / renderPluginPrimaryAction / populatePluginOverflowMenu.
  import { t } from '@mcp-gateway/ui/core/i18n'
  import type { ClientConfigStatus, ClientPluginStatus } from '$data/clients'
  import { Button, QuietStatus } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import Identity from './Identity.svelte'
  import OverflowMenu, { type OverflowMenuItem } from './OverflowMenu.svelte'

  type Props = {
    row: ClientPluginStatus
    legacy?: ClientConfigStatus
    busyKey: string
    divider: boolean
    onplugin: (action: 'install' | 'update' | 'remove') => void
    onconfig: (action: 'write' | 'update' | 'revoke') => void
    onverify: () => void
    oncopyprompt: () => void
    onhook: () => void
    oninspect: () => void
  }
  let { row, legacy, busyKey, divider, onplugin, onconfig, onverify, oncopyprompt, onhook, oninspect }: Props = $props()
  const rowBusy = $derived(busyKey.startsWith(`plugin:${row.id}:`) || busyKey.startsWith(`config:${row.id}:`))

  const state = $derived(t(row.state))
  const fullDetail = $derived([row.detail, ...(row.warnings ?? [])].filter(Boolean).join('\n'))

  // pluginRowSubtitle: [text, warnTone]
  const subtitle = $derived.by((): [string, boolean] => {
    if (row.available_version) return [t('ops.plugin-update-available', row.available_version), false]
    switch (row.state) {
      case 'client.state.existing-plugin':
      case 'client.state.config-changed':
      case 'client.state.config-error':
      case 'client.state.record-error':
      case 'client.state.update-required':
      case 'client.state.disabled':
        return [state, true]
      case 'client.state.upgradable':
        return [row.cli_available ? t('ops.legacy-global-mcp') : t('ops.legacy-mcp-no-cli'), true]
      case 'client.state.not-installed':
        return row.cli_available ? ['', false] : [t('ops.cli-not-detected'), false]
      case 'client.state.installed': {
        const ver = row.installed_version ? `v${row.installed_version}` : ''
        const w = row.warnings?.[0]
        if (w) return [ver ? `${ver} · ${w}` : w, true]
        return [ver, false]
      }
      default:
        return ['', false]
    }
  })

  type Primary = 'update' | 'upgrade' | 'install' | 'installed' | 'install-disabled' | 'inspect'
  const primary = $derived.by((): Primary => {
    if (row.can_update) return 'update'
    if (row.can_install && row.has_legacy_mcp) return 'upgrade'
    if (row.can_install) return 'install'
    if (row.state === 'client.state.installed') return 'installed'
    if (!row.cli_available && (row.state === 'client.state.not-installed' || row.state === 'client.state.upgradable')) return 'install-disabled'
    return 'inspect'
  })
  const disabledLabel = $derived(row.has_legacy_mcp ? t('ops.upgrade-to-plugin') : t('ops.install-plugin'))

  const menuItems = $derived.by(() => {
    const items: OverflowMenuItem[] = [
      { label: t('ops.copy-verify-prompt'), onselect: oncopyprompt },
      { label: t('ops.view-hook-config'), onselect: onhook },
    ]
    const dangerItems: OverflowMenuItem[] = []
    if (legacy) {
      if (legacy.can_update) items.push({ label: t('ops.update-mcp-config'), onselect: () => onconfig('update') })
      else if (legacy.can_write) items.push({ label: t('ops.write-mcp-config'), onselect: () => onconfig('write') })
      else if (legacy.can_revoke) dangerItems.push({ label: t('ops.revoke-mcp-config'), danger: true, onselect: () => onconfig('revoke') })
    }
    if (row.can_remove) dangerItems.push({ label: t('ops.remove-plugin'), danger: true, onselect: () => onplugin('remove') })
    if (dangerItems.length > 0) items.push({ separator: true }, ...dangerItems)
    return items
  })
</script>

<div class="line" class:divider>
  <Identity id={row.id} name={row.name} path={row.path}>
    {#snippet extra()}
      {#if subtitle[0]}
        <span class="sub ellipsis" class:warn={subtitle[1]} title={fullDetail || undefined}>{subtitle[0]}</span>
      {/if}
    {/snippet}
  </Identity>

  <div class="actions">
    {#if primary === 'update'}
      <span class="tip" title={fullDetail || undefined}>
        <Button variant="warning" size="sm" loading={busyKey === `plugin:${row.id}:update`} onclick={() => onplugin('update')}>{t('ops.update-plugin')}</Button>
      </span>
    {:else if primary === 'upgrade'}
      <span class="tip" title={fullDetail || undefined}><Button variant="primary" size="sm" loading={busyKey === `plugin:${row.id}:install`} onclick={() => onplugin('install')}>{t('ops.upgrade-to-plugin')}</Button></span>
    {:else if primary === 'install'}
      <span class="tip" title={fullDetail || undefined}><Button variant="primary" size="sm" loading={busyKey === `plugin:${row.id}:install`} onclick={() => onplugin('install')}>{t('ops.install-plugin')}</Button></span>
    {:else if primary === 'installed'}
      <span class="installed-status" title={fullDetail || undefined}>
        <QuietStatus label={t('ops.installed-check')} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-muted)" />
      </span>
      <span class="tip" title={t('ops.verify-tip')}><Button size="sm" onclick={onverify}>{t('ops.verify-connection')}</Button></span>
    {:else if primary === 'install-disabled'}
      <span class="tip" title={fullDetail || undefined}><Button size="sm" disabled>{disabledLabel}</Button></span>
    {:else}
      <span class="tip" title={fullDetail || undefined}><Button size="sm" disabled={rowBusy} onclick={oninspect}>{t('ops.view-reason')}</Button></span>
    {/if}
    <OverflowMenu label={t('ops.more-actions-for', row.name)} disabled={rowBusy} items={menuItems} />
  </div>
</div>

<style>
  .line { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-4) var(--sail-space-5); gap: var(--sail-space-3); }
  .line.divider { border-top: 1px solid var(--sail-divider); }
  .sub { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .sub.warn { color: var(--sail-warning-ink); }
  .actions { display: flex; align-items: center; gap: var(--sail-space-2); flex-shrink: 0; }
  .installed-status { display: inline-flex; align-items: center; margin-right: var(--sail-space-1); }
  .tip { display: inline-flex; }
</style>
