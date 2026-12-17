<script lang="ts">
  // settings.go renderGeneral: appearance (theme, language) and startup.
  import { Segmented, Toggle } from '@mcp-gateway/ui/sail'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import { platformPreferences, setPreference } from '$data/settings'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  let login = $state(platformPreferences().login)
  let alwaysShowInDock = $state(platformPreferences().alwaysShowInDock)
  let communityTelemetry = $state(platformPreferences().communityTelemetry)
  let savingTelemetry = $state(false)
  const isMac = $derived(platformPreferences().platform.startsWith('darwin/'))
  import { Group, Row } from '@mcp-gateway/ui/views/settings'

  async function changeTelemetry(enabled: boolean) {
    const previous = !enabled
    savingTelemetry = true
    try {
      await setPreference('communityTelemetry', String(enabled))
      communityTelemetry = enabled
    } catch (error) {
      communityTelemetry = previous
      toast(String(error), 'danger')
    } finally {
      savingTelemetry = false
    }
  }

  const themeParam = ['', 'light', 'dark']
  const themeIdx = $derived(Math.max(0, themeParam.indexOf(route.param('theme'))))
  const lang = $derived(route.param('lang') === 'en' ? 1 : 0)
  const prefSeq = new Map<string, number>()
  const confirmedPref = new Map<string, string>()

  function readCurrent(key: string): string {
    if (key === 'login') return String(login)
    if (key === 'alwaysShowInDock') return String(alwaysShowInDock)
    if (key === 'theme') return route.param('theme') || 'system'
    if (key === 'lang') return route.param('lang') === 'en' ? 'en' : 'zh-CN'
    return ''
  }

  function applyLocal(key: string, value: string) {
    if (key === 'login') login = value === 'true'
    else if (key === 'alwaysShowInDock') alwaysShowInDock = value === 'true'
    else route.setParam(key, value === 'system' || value === 'zh-CN' ? null : value)
  }

  async function change(key: string, value: string) {
    if (!confirmedPref.has(key)) confirmedPref.set(key, readCurrent(key))
    const seq = (prefSeq.get(key) ?? 0) + 1
    prefSeq.set(key, seq)
    applyLocal(key, value)
    try {
      await setPreference(key, value)
      confirmedPref.set(key, value)
      if (prefSeq.get(key) === seq) confirmedPref.delete(key)
    } catch (error) {
      if (prefSeq.get(key) === seq) {
        const fallback = confirmedPref.get(key)
        if (fallback !== undefined) applyLocal(key, fallback)
        confirmedPref.delete(key)
      }
      toast(String(error), 'danger')
    }
  }
</script>

<Group title={t('settings.general.appearance')}>
  <Row first label={t('settings.general.theme')}>
    {#snippet right()}
      <Segmented value={themeIdx} onchange={(i) => change('theme',themeParam[i] || 'system')} options={[t('settings.general.theme_system'), t('settings.general.theme_light'), t('settings.general.theme_dark')]} />
    {/snippet}
  </Row>
  <Row label={t('settings.general.language')}>
    {#snippet right()}
      <Segmented value={lang} onchange={(index) => change('lang', index === 1 ? 'en' : 'zh-CN')} options={[t('settings.general.lang_zh'), t('settings.general.lang_en')]} />
    {/snippet}
  </Row>
</Group>
<Group title={t('settings.general.startup')}>
  <Row first label={t('settings.general.open_at_login')}>
    {#snippet right()}<Toggle checked={login} onchange={(v) => change('login',String(v))} label={t('settings.general.open_at_login')} />{/snippet}
  </Row>
  {#if isMac}
    <Row label={t('settings.general.always_show_in_dock')}>
      {#snippet right()}<Toggle checked={alwaysShowInDock} onchange={(v) => change('alwaysShowInDock',String(v))} label={t('settings.general.always_show_in_dock')} />{/snippet}
    </Row>
  {/if}
</Group>

{#if platformPreferences().stable}
  <Group title={t('settings.general.privacy')}>
    <Row first label={t('settings.general.community_telemetry')} hint={t('settings.general.community_telemetry_hint')}>
      {#snippet right()}
        <Toggle bind:checked={communityTelemetry} disabled={savingTelemetry} onchange={changeTelemetry} label={t('settings.general.community_telemetry')} />
      {/snippet}
    </Row>
  </Group>
{/if}
