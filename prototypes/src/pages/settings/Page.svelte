<script lang="ts">
  // cmd/gateway-desktop/internal/settings/settings.go RenderSettings: title, tab bar, active tab.
  import { toast } from '$lib/toast.svelte'
  import type { PageProps } from '../index'
  import { SectionHeader, Segmented } from '$lib/sail'
  import { t } from '$lib/i18n'
  import { scenario, type ScenarioId } from '$lib/mock/scenario.svelte'
  import { settingsState, desktopInfo, type SettingsState } from '$lib/mock/settings'
  import type { ModelProfile } from '$lib/mock/types'
  import ModelTab from './ModelTab.svelte'
  import GeneralTab from './GeneralTab.svelte'
  import GatewayTab from './GatewayTab.svelte'
  import AboutTab from './AboutTab.svelte'
  import ProfileDialog, { type SaveInput } from './ProfileDialog.svelte'

  let { path: _path }: PageProps = $props()

  let tab = $state(0)
  let st = $state<SettingsState>({ profiles: [], credentialsPersistent: true })
  let seeded: ScenarioId | null = null
  let dlg = $state<{ gen: number; profile: ModelProfile } | null>(null)
  // Re-seed local (editable) state whenever the scenario switches.
  $effect.pre(() => {
    const s = scenario()
    if (s !== seeded) {
      seeded = s
      st = structuredClone(settingsState(s))
      dlg = null
    }
  })
  const info = $derived(desktopInfo(scenario()))

  let gen = 0
  let activating = $state('')
  const blank: ModelProfile = { id: '', base_url: '', model: '', active: false, key_configured: false, max_tools: 0, timeout_seconds: 0 }
  function openProfile(p: ModelProfile | null) {
    dlg = { gen: ++gen, profile: p ?? blank }
  }

  function activate(p: ModelProfile) {
    activating = p.id
    setTimeout(() => {
      st.profiles.forEach((x) => (x.active = x.id === p.id))
      activating = ''
      toast(t('settings.model.activated', p.model))
    }, 450)
  }

  function save(v: SaveInput) {
    const existing = st.profiles.find((x) => x.id === v.id)
    if (existing) {
      Object.assign(existing, { base_url: v.base_url, model: v.model, max_tools: v.max_tools, timeout_seconds: v.timeout_seconds })
      if (v.apiKey) existing.key_configured = true
      else if (v.clearKey) existing.key_configured = false
    } else {
      // The first profile becomes the active one; others keep the current choice.
      st.profiles.push({
        id: `mp-${Date.now()}`, base_url: v.base_url, model: v.model, max_tools: v.max_tools, timeout_seconds: v.timeout_seconds,
        key_configured: v.apiKey !== '', active: st.profiles.length === 0,
      })
    }
    dlg = null
    toast(v.apiKey && !st.credentialsPersistent ? t('settings.profile.saved_memory') : t('settings.profile.saved'))
  }

  function remove(id: string) {
    const wasActive = st.profiles.find((x) => x.id === id)?.active
    st.profiles = st.profiles.filter((x) => x.id !== id)
    if (wasActive && st.profiles.length > 0) st.profiles[0].active = true
    dlg = null
    toast(t('settings.profile.deleted'))
  }
</script>

<div class="page">
  <SectionHeader title={t('settings.title')} />
  <div class="tabs"><Segmented bind:value={tab} options={[t('settings.tab.model'), t('settings.tab.general'), t('settings.tab.gateway'), t('settings.tab.about')]} /></div>
  {#if tab === 1}
    <GeneralTab />
  {:else if tab === 2}
    <GatewayTab {info} />
  {:else if tab === 3}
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
