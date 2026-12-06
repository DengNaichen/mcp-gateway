<script lang="ts">
  // cmd/gateway-desktop/internal/settings/settings.go RenderSettings: title, tab bar, active tab.
  import { untrack } from 'svelte'
  import { preferences, settingsSession } from './state.svelte'
  import { toast } from '$lib/toast.svelte'
  import type { PageProps } from '../index'
  import { SectionHeader, Segmented } from '$lib/sail'
  import { t } from '$lib/i18n'
  import { scenario } from '$data/scenario.svelte'
  import { changeProfile, desktopInfo } from '$data/settings'
  import type { ModelProfile } from '$data/types'
  import ModelTab from './ModelTab.svelte'
  import GeneralTab from './GeneralTab.svelte'
  import GatewayTab from './GatewayTab.svelte'
  import AboutTab from './AboutTab.svelte'
  import ProfileDialog, { type SaveInput } from './ProfileDialog.svelte'

  let { path: _path }: PageProps = $props()

  const st = $derived.by(() => {
    const sc = scenario()
    return untrack(() => settingsSession(sc))
  })
  let dlg = $state<{ gen: number; profile: ModelProfile } | null>(null)
  $effect.pre(() => {
    scenario()
    dlg = null
  })
  const info = $derived(desktopInfo(scenario()))

  let gen = 0
  let activating = $state('')
  const blank: ModelProfile = { id: '', base_url: '', model: '', active: false, key_configured: false, max_tools: 0, timeout_seconds: 0 }
  function openProfile(p: ModelProfile | null) {
    dlg = { gen: ++gen, profile: p ?? blank }
  }

  async function activate(p: ModelProfile) {
    if (activating) return
    activating = p.id
    try {
      st.profiles = await changeProfile('activate', p.id, st.profiles)
      toast(t('settings.model.activated', p.model))
    } catch (error) { toast(String(error),'danger') }
    finally { activating = '' }
  }
  async function save(v: SaveInput) {
    st.profiles = await changeProfile('save', v.id, st.profiles, v)
    dlg = null
    toast(t(v.apiKey && !st.credentialsPersistent ? 'settings.profile.saved_memory' : 'settings.profile.saved'))
  }
  async function remove(id: string) {
    st.profiles = await changeProfile('delete', id, st.profiles)
    dlg = null
    toast(t('settings.profile.deleted'))
  }
</script>

<div class="page">
  <SectionHeader title={t('settings.title')} />
  <div class="tabs"><Segmented bind:value={preferences.tab} options={[t('settings.tab.model'), t('settings.tab.general'), t('settings.tab.gateway'), t('settings.tab.about')]} /></div>
  {#if preferences.tab === 1}
    <GeneralTab />
  {:else if preferences.tab === 2}
    <GatewayTab {info} />
  {:else if preferences.tab === 3}
    <AboutTab {info} state={st} />
  {:else}
    <ModelTab profiles={st.profiles} credentialsPersistent={st.credentialsPersistent} {activating} onedit={openProfile} onactivate={activate} />
  {/if}
</div>

{#if dlg}
  {#key dlg.gen}
    <ProfileDialog profile={dlg.profile} credentialsPersistent={st.credentialsPersistent} onsave={save} ondelete={remove} onclose={() => (dlg = null)} />
  {/key}
{/if}


<style>
  .page { display: flex; flex-direction: column; width: 100%; max-width: 760px; gap: 24px; }
  .tabs { display: flex; width: 100%; }
</style>
