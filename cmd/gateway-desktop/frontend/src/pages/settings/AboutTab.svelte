<script lang="ts">
  // settings.go renderAbout: version + channel badge, auto update, diagnostics.
  import { copyWithToast } from '@mcp-gateway/ui/core/clipboard'
  import Icon from '@mcp-gateway/ui/core/Icon.svelte'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { Badge, Button, Toggle } from '@mcp-gateway/ui/sail'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { openExternal, setPreference, platformPreferences, type DesktopInfo, type SettingsState } from '$data/settings'
  let autoUpdate = $state(platformPreferences().automaticUpdates)
  let autoUpdateSeq = 0
  let confirmedAutoUpdate: boolean | undefined

  async function toggleAutoUpdate(v: boolean) {
    if (confirmedAutoUpdate === undefined) confirmedAutoUpdate = autoUpdate
    const seq = ++autoUpdateSeq
    autoUpdate = v
    try {
      await setPreference('automaticUpdates', String(v))
      confirmedAutoUpdate = v
      if (autoUpdateSeq === seq) confirmedAutoUpdate = undefined
    } catch (e) {
      if (autoUpdateSeq === seq && confirmedAutoUpdate !== undefined) {
        autoUpdate = confirmedAutoUpdate
        confirmedAutoUpdate = undefined
      }
      toast(String(e), 'danger')
    }
  }
  import Group from './Group.svelte'
  import Row from './Row.svelte'

  let { info, state: st }: { info: DesktopInfo; state: SettingsState } = $props()

  const channelLabel = $derived(info.channel === 'dev' ? 'Dev' : 'Stable')

  // Plain-text support summary; never carries credentials, model endpoints or upstream URLs.
  function diagnostics(): string {
    return [
      `${info.name} ${info.version} (${channelLabel})`,
      `plugin ${info.pluginVersion}`,
      `os ${platformPreferences().platform}`,
      `mcp ${info.mcpUrl}`,
      `listen ${info.listenAddr}`,
      `model profiles ${st.profiles.length}, configured ${st.profiles.length > 0}, ready ${st.profiles.some((p) => p.active)}`,
      `credentials persistent ${st.credentialsPersistent}`,
    ].join('\n')
  }
  function copyDiag() {
    void copyWithToast(diagnostics(), t('settings.about.diagnostics_copied'))
  }
</script>

<Group>
  <Row first label={info.name} hint={t('settings.about.version', info.version, info.pluginVersion)}>
    {#snippet right()}<Badge tone={info.channel === 'dev' ? 'info' : 'neutral'} label={channelLabel} />{/snippet}
  </Row>
  <Row label={t('settings.about.github')} hint="DengNaichen/mcp-gateway">
    {#snippet right()}
      <Button size="sm" onclick={() => void openExternal('issues').catch((e) => toast(String(e), 'danger'))}>
        <span>{t('settings.about.report_issue')}</span>
        <Icon name="arrowUpRight" size={12} />
      </Button>
      <Button size="sm" onclick={() => void openExternal('github').catch((e) => toast(String(e), 'danger'))}>
        <span>{t('settings.about.open_repo')}</span>
        <Icon name="arrowUpRight" size={12} />
      </Button>
    {/snippet}
  </Row>
  <Row label={t('settings.about.auto_update')} hint={info.updatesSupported ? '' : t('settings.about.auto_update_dev')}>
    {#snippet right()}
      {#if info.updatesSupported}
        <Button size="sm" onclick={()=>setPreference('update','').catch(e=>toast(String(e),'danger'))}>{t('settings.about.check_update')}</Button>
        <Toggle checked={autoUpdate} onchange={(v) => void toggleAutoUpdate(v)} label={t('settings.about.auto_update')} />
      {/if}
    {/snippet}
  </Row>
  <Row label={t('settings.about.diagnostics')} hint={t('settings.about.diagnostics_hint')}>
    {#snippet right()}<Button size="sm" onclick={copyDiag}>{t('settings.about.copy')}</Button>{/snippet}
  </Row>
</Group>
