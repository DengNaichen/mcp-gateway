<script lang="ts">
  // RenderSkillAllowlistSection: flush card with header, inline form, rows.
  import { t } from '$lib/i18n'
  import { AlertBox, Button, FlushCard, ListCardHeader, Modal, TextInput, Toggle } from '$lib/sail'
  import { scenario } from '$data/scenario.svelte'
  import { toast } from '$lib/toast.svelte'
  import { buildSkill, deleteSkill, newDraft, saveSkill, scopeText, skillsFor, toggleSkill } from './skillStore.svelte'

  const s = $derived(scenario())
  const skills = $derived(skillsFor(s))
  let adding = $state(false)
  let draft = $state(newDraft())
  let formErr = $state('')
  let confirmId = $state('')
  let confirmOpen = $state(false)
  let deleting = $state(false)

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
    if (deleting) return
    deleting = true
    try {
      await deleteSkill(s, confirmId)
      confirmOpen = false
      toast(t('skills.deleted', confirmId))
    } catch (error) {
      toast(String(error), 'danger')
    } finally {
      deleting = false
    }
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
        <div class="w170"><TextInput mono bind:value={draft.id} placeholder="skill_id" /></div>
        <div class="w170"><TextInput bind:value={draft.name} placeholder={t('skills.name-placeholder')} /></div>
        <div class="pf"><span class="pl">{t('ops.repo-label')}</span><div class="w150"><TextInput mono bind:value={draft.repos} placeholder={t('skills.allowlist-placeholder')} /></div></div>
        <div class="pf"><span class="pl">{t('ops.services')}</span><div class="w150"><TextInput mono bind:value={draft.services} placeholder={t('skills.allowlist-placeholder')} /></div></div>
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
      <Toggle checked={sk.enabled} label={t('skills.toggle', sk.id)} onchange={(v) => void toggleSkill(s, sk, v).catch((error) => toast(String(error), 'danger'))} />
      <Button size="sm" onclick={() => { confirmId = sk.id; confirmOpen = true }}>{t('skills.delete')}</Button>
    </div>
  {/each}
</FlushCard>

<Modal bind:open={confirmOpen} width={420}>
  <span class="ctitle">{t('skills.delete-confirm-title')}</span>
  <span class="cbody">{t('skills.delete-confirm-body', confirmId)}</span>
  <div class="cfoot">
    <Button disabled={deleting} onclick={() => (confirmOpen = false)}>{t('common.cancel')}</Button>
    <Button variant="danger" disabled={deleting} onclick={remove}>{t('skills.delete')}</Button>
  </div>
</Modal>

<style>
  .form { display: flex; flex-direction: column; width: 100%; padding: var(--sail-space-4) var(--sail-space-5); gap: var(--sail-space-3); background: var(--sail-bg-subtle); border-bottom: 1px solid var(--sail-divider); }
  .fields { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sail-space-3); width: 100%; }
  .w170 { width: 170px; }
  .w150 { width: 150px; }
  .pf { display: flex; flex-direction: column; gap: var(--sail-space-1); }
  .pl { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-muted); }
  .form-foot { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .hint { min-width: 0; font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .btns { display: flex; gap: var(--sail-space-2); flex-shrink: 0; }
  .empty { width: 100%; padding: var(--sail-space-4) var(--sail-space-5); font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .srow { display: flex; align-items: center; width: 100%; padding: var(--sail-space-3) var(--sail-space-5); gap: var(--sail-space-4); }
  .srow.divider { border-bottom: 1px solid var(--sail-divider); }
  .sid { display: flex; align-items: baseline; flex-shrink: 0; width: 240px; gap: var(--sail-space-2); }
  .id { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; user-select: text; }
  .off .id { color: var(--sail-ink-faint); }
  .sname { min-width: 0; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .scope { flex: 1 1 0; min-width: 0; font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .off .scope { color: var(--sail-ink-faint); }
  .ctitle { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); }
  .cbody { font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-muted); }
  .cfoot { display: flex; justify-content: flex-end; gap: var(--sail-space-2); }
</style>
