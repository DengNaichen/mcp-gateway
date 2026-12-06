<script lang="ts">
  // RenderSkillAllowlistSection: flush card with header, inline form, rows.
  import { t } from '$lib/i18n'
  import { AlertBox, Button, FlushCard, ListCardHeader, Modal, TextInput, Toggle } from '$lib/sail'
  import { scenario } from '$data/scenario.svelte'
  import { toast } from '$lib/toast.svelte'
  import { buildSkill, deleteSkill, newDraft, saveSkill, scopeText, skillsFor } from './skillStore.svelte'

  const s = $derived(scenario())
  const skills = $derived(skillsFor(s))
  let adding = $state(false)
  let draft = $state(newDraft())
  let formErr = $state('')
  let confirmId = $state('')
  let confirmOpen = $state(false)

  function start() {
    adding = true
    formErr = ''
    draft = newDraft()
  }
  async function save() {
    const r = buildSkill(draft)
    if (r.err || !r.skill) {
      formErr = r.err ?? ''
      return
    }
    try { await saveSkill(s,r.skill) } catch(error){formErr=String(error);return}
    adding = false
    toast(t('skills.saved', r.skill.id))
  }
  async function remove() {
    try{await deleteSkill(s,confirmId)}catch(error){toast(String(error),'danger');return}
    confirmOpen = false
    toast(t('skills.deleted', confirmId))
  }
</script>

<FlushCard>
  <ListCardHeader title={t('skills.title')} note={t('skills.note')}>
    {#snippet right()}
      {#if !adding}<Button size="sm" onclick={start}>{t('skills.add')}</Button>{/if}
    {/snippet}
  </ListCardHeader>

  {#if adding}
    <div class="form">
      <div class="fields">
        <div class="w170 mono-in"><TextInput bind:value={draft.id} placeholder="skill_id" /></div>
        <div class="w170"><TextInput bind:value={draft.name} placeholder={t('skills.name-placeholder')} /></div>
        <div class="pf"><span class="pl">{t('ops.repo-label')}</span><div class="w150 mono-in"><TextInput bind:value={draft.repos} placeholder={t('skills.allowlist-placeholder')} /></div></div>
        <div class="pf"><span class="pl">{t('ops.services')}</span><div class="w150 mono-in"><TextInput bind:value={draft.services} placeholder={t('skills.allowlist-placeholder')} /></div></div>
      </div>
      {#if formErr}<AlertBox tone="danger" title={t('skills.save-failed')} detail={formErr} />{/if}
      <div class="form-foot">
        <span class="hint">{t('skills.allowlist-hint')}</span>
        <div class="btns">
          <Button size="sm" onclick={() => { adding = false; formErr = '' }}>{t('common.cancel')}</Button>
          <Button size="sm" variant="primary" onclick={save}>{t('skills.save')}</Button>
        </div>
      </div>
    </div>
  {/if}

  {#if skills.length === 0 && !adding}
    <div class="empty"><span>{t('skills.empty')}</span></div>
  {/if}
  {#each skills as sk, i (sk.id)}
    {@const scope = scopeText(sk, s)}
    <div class="srow" class:divider={i !== skills.length - 1} class:off={!sk.enabled}>
      <div class="sid">
        <span class="id mono">{sk.id}</span>
        {#if sk.name && sk.name !== sk.id}<span class="sname">{sk.name}</span>{/if}
      </div>
      <span class="scope" title={scope}>{scope}</span>
      <Toggle checked={sk.enabled} label={t('skills.toggle', sk.id)} onchange={(v) => saveSkill(s, { ...sk, enabled: v }).catch(error=>toast(String(error),'danger'))} />
      <Button size="sm" onclick={() => { confirmId = sk.id; confirmOpen = true }}>{t('skills.delete')}</Button>
    </div>
  {/each}
</FlushCard>

<Modal bind:open={confirmOpen} width={420}>
  <span class="ctitle">{t('skills.delete-confirm-title')}</span>
  <span class="cbody">{t('skills.delete-confirm-body', confirmId)}</span>
  <div class="cfoot">
    <Button onclick={() => (confirmOpen = false)}>{t('common.cancel')}</Button>
    <Button variant="danger" onclick={remove}>{t('skills.delete')}</Button>
  </div>
</Modal>

<style>
  .form { display: flex; flex-direction: column; width: 100%; padding: 14px 20px; gap: 12px; background: var(--sail-bg-subtle); border-bottom: 1px solid var(--sail-divider); }
  .fields { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; width: 100%; }
  .w170 { width: 170px; }
  .w150 { width: 150px; }
  .mono-in :global(input) { font-family: "SF Mono", ui-monospace, Menlo, monospace; }
  .pf { display: flex; flex-direction: column; gap: 4px; }
  .pl { font-size: 11.5px; font-weight: 600; color: var(--sail-ink-muted); }
  .form-foot { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .hint { min-width: 0; font-size: 11.5px; color: var(--sail-ink-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .btns { display: flex; gap: 8px; flex-shrink: 0; }
  .empty { width: 100%; padding: 16px 20px; font-size: 12.5px; color: var(--sail-ink-muted); }
  .srow { display: flex; align-items: center; width: 100%; padding: 12px 20px; gap: 14px; }
  .srow.divider { border-bottom: 1px solid var(--sail-divider); }
  .sid { display: flex; align-items: baseline; flex-shrink: 0; width: 240px; gap: 8px; }
  .id { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; user-select: text; }
  .off .id { color: var(--sail-ink-faint); }
  .sname { min-width: 0; font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .scope { flex: 1 1 0; min-width: 0; font-size: 12.5px; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .off .scope { color: var(--sail-ink-faint); }
  .ctitle { font-size: 15px; font-weight: 700; color: var(--sail-ink-strong); }
  .cbody { font-size: 12.5px; line-height: 1.45; color: var(--sail-ink-muted); }
  .cfoot { display: flex; justify-content: flex-end; gap: 8px; }
</style>
