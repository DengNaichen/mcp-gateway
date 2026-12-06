<script lang="ts">
  // settings.go renderGeneral: appearance (theme, language) and startup.
  import { Segmented, Toggle } from '$lib/sail'
  import { t } from '$lib/i18n'
  import { route } from '$lib/router.svelte'
  import { platformPreferences, setPreference } from '$data/settings'
  import { toast } from '$lib/toast.svelte'
  let login = $state(platformPreferences().login)
  let alwaysShowInDock = $state(platformPreferences().alwaysShowInDock)
  const isMac = $derived(platformPreferences().platform.startsWith('darwin/'))
  import Group from './Group.svelte'
  import Row from './Row.svelte'

  const themeParam = ['', 'light', 'dark']
  const themeIdx = $derived(Math.max(0, themeParam.indexOf(route.param('theme'))))
  const lang = $derived(route.param('lang') === 'en' ? 1 : 0)

  async function change(key: string, value: string) {
    try {
      await setPreference(key,value)
      if (key === 'login') login = value === 'true'
      else if (key === 'alwaysShowInDock') alwaysShowInDock = value === 'true'
      else route.setParam(key, value === 'system' || value === 'zh-CN' ? null : value)
    } catch (error) { toast(String(error),'danger') }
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
