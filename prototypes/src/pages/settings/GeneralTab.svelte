<script lang="ts">
  // settings.go renderGeneral: appearance (theme, language) and startup.
  import { Segmented, Toggle } from '$lib/sail'
  import { t } from '$lib/i18n'
  import { route } from '$lib/router.svelte'
  import { preferences } from './state.svelte'
  import Group from './Group.svelte'
  import Row from './Row.svelte'

  const themeParam = ['', 'light', 'dark']
  const themeIdx = $derived(Math.max(0, themeParam.indexOf(route.param('theme'))))
  const lang = $derived(route.param('lang') === 'en' ? 1 : 0)

  function setTheme(i: number) {
    route.setParam('theme', themeParam[i] || null)
  }
</script>

<Group title={t('settings.general.appearance')}>
  <Row first label={t('settings.general.theme')}>
    {#snippet right()}
      <Segmented value={themeIdx} onchange={setTheme} options={[t('settings.general.theme_system'), t('settings.general.theme_light'), t('settings.general.theme_dark')]} />
    {/snippet}
  </Row>
  <Row label={t('settings.general.language')}>
    {#snippet right()}
      <Segmented value={lang} onchange={(index) => route.setParam('lang', index === 1 ? 'en' : null)} options={[t('settings.general.lang_zh'), t('settings.general.lang_en')]} />
    {/snippet}
  </Row>
</Group>
<Group title={t('settings.general.startup')}>
  <Row first label={t('settings.general.open_at_login')}>
    {#snippet right()}<Toggle bind:checked={preferences.openAtLogin} label={t('settings.general.open_at_login')} />{/snippet}
  </Row>
</Group>
