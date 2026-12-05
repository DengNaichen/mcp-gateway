<script lang="ts">
  // renderPluginRow / renderPluginPrimaryAction / populatePluginOverflowMenu.
  import { t } from '$lib/i18n'
  import type { ClientConfigStatus, ClientPluginStatus } from '$lib/mock/clients'
  import { Button } from '$lib/sail'
  import '$lib/sail/sail.css'
  import Identity from './Identity.svelte'
  import OverflowMenu from './OverflowMenu.svelte'

  type Props = {
    row: ClientPluginStatus
    legacy?: ClientConfigStatus
    busy: boolean
    divider: boolean
    onplugin: (action: 'install' | 'update' | 'remove') => void
    onconfig: (action: 'write' | 'update' | 'revoke') => void
    onverify: () => void
    oncopyprompt: () => void
    onhook: () => void
    oninspect: () => void
  }
  let { row, legacy, busy, divider, onplugin, onconfig, onverify, oncopyprompt, onhook, oninspect }: Props = $props()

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
    const items = [
      { label: t('ops.copy-verify-prompt'), onselect: oncopyprompt },
      { label: t('ops.view-hook-config'), onselect: onhook },
    ]
    if (legacy) {
      if (legacy.can_update) items.push({ label: t('ops.update-mcp-config'), onselect: () => onconfig('update') })
      else if (legacy.can_write) items.push({ label: t('ops.write-mcp-config'), onselect: () => onconfig('write') })
      else if (legacy.can_revoke) items.push({ label: t('ops.revoke-mcp-config'), onselect: () => onconfig('revoke') })
    }
    if (row.can_remove) items.push({ label: t('ops.remove-plugin'), onselect: () => onplugin('remove') })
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
        <button class="update sail-elev-control" type="button" aria-label={t('ops.update-plugin-for', row.name)} disabled={busy} onclick={() => onplugin('update')}>{t('ops.update-plugin')}</button>
      </span>
    {:else if primary === 'upgrade'}
      <span class="tip" title={fullDetail || undefined}><Button variant="primary" size="sm" disabled={busy} onclick={() => onplugin('install')}>{t('ops.upgrade-to-plugin')}</Button></span>
    {:else if primary === 'install'}
      <span class="tip" title={fullDetail || undefined}><Button variant="primary" size="sm" disabled={busy} onclick={() => onplugin('install')}>{t('ops.install-plugin')}</Button></span>
    {:else if primary === 'installed'}
      <span class="tip" title={fullDetail ? `${fullDetail}\n${t('ops.verify-tip')}` : t('ops.verify-tip')}><Button size="sm" onclick={onverify}>{t('ops.installed-check')}</Button></span>
    {:else if primary === 'install-disabled'}
      <span class="tip" title={fullDetail || undefined}><Button size="sm" disabled>{disabledLabel}</Button></span>
    {:else}
      <span class="tip" title={fullDetail || undefined}><Button size="sm" disabled={busy} onclick={oninspect}>{t('ops.inspect-config')}</Button></span>
    {/if}
    <OverflowMenu label={t('ops.more-actions-for', row.name)} disabled={busy} items={menuItems} />
  </div>
</div>

<style>
  .line { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 14px 18px; gap: 12px; }
  .line.divider { border-top: 1px solid var(--sail-divider); }
  .sub { font-size: 12px; color: var(--sail-ink-muted); }
  .sub.warn { color: var(--sail-warning-ink); }
  .actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
  .tip { display: inline-flex; }
  /* Go: fixed amber button (#b45309, white text). Tokens only here: in dark
     the warning ink is too light for white text, so it uses the warning surface. */
  .update { display: inline-flex; align-items: center; justify-content: center; height: 28px; padding: 0 10px; border: 0; border-radius: 6px; background: var(--sail-warning-ink); color: var(--sail-on-accent); font-size: 12px; font-weight: 500; white-space: nowrap; }
  .update::before { display: none; }
  .update:hover:not(:disabled) { filter: brightness(0.88); }
  .update:active:not(:disabled) { filter: brightness(0.7); box-shadow: none; }
  .update:disabled { opacity: 0.5; cursor: default; }
  :global(:root[data-theme="dark"]) .update { background: var(--sail-warning-border); color: var(--sail-warning-ink); }
</style>
