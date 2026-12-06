<script lang="ts">
  // policy.go renderPolicyRulesSection: extra deny / approve rules above the baseline grants.
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { AlertBox, Badge, Button, FlushCard, ListCardHeader, Segmented, Select, TextInput, Toggle } from '$lib/sail'
  import type { PolicyRule } from '$data/scopes'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import type { ReposStore } from './store.svelte'

  let { store }: { store: ReposStore } = $props()

  const effects = ['deny', 'approve']
  const accesses = ['*', 'ro', 'rw']

  // BuildPolicyRuleOptions
  const opts = $derived.by(() => {
    const anyRepo = t('policy.any-repo')
    const anySvc = t('policy.any-service')
    const repoLabelToKey: Record<string, string> = { [anyRepo]: '*' }
    const repoKeyToName: Record<string, string> = { '*': '*' }
    for (const r of store.repositories) {
      let lbl = r.name || r.id
      if (lbl in repoLabelToKey) lbl = `${lbl} (${r.id})`
      repoLabelToKey[lbl] = r.id
      repoKeyToName[r.id] = lbl
    }
    const svcToId: Record<string, string> = { [anySvc]: '*' }
    const svcToName: Record<string, string> = { '*': '*' }
    for (const s of store.realServers) {
      let lbl = s.name || s.id
      if (lbl in svcToId) lbl = `${lbl} (${s.id})`
      svcToId[lbl] = s.id
      svcToName[s.id] = lbl
    }
    return { anyRepo, anySvc, repoLabelToKey, repoKeyToName, svcToId, svcToName }
  })

  // sortPolicyRulesForDisplay: global rules first, server order inside each group.
  const rules = $derived([...(store.policies.rules ?? [])].sort((a, b) => Number(b.repo_key === '*') - Number(a.repo_key === '*')))

  let adding = $state(false)
  let saving = $state(false)
  let effectIdx = $state(0)
  let accessIdx = $state(0)
  let repoLabel = $state('')
  let svcLabel = $state('')
  let tools = $state('')
  let reason = $state('')
  let formErr = $state('')
  let busy = $state<Record<string, boolean>>({})
  let confirm = $state<{ open: boolean; id: string }>({ open: false, id: '' })

  function open() {
    adding = true
    formErr = ''
    effectIdx = 0
    accessIdx = 0
    repoLabel = opts.anyRepo
    svcLabel = opts.anySvc
    tools = ''
    reason = ''
  }

  async function save() {
    if (saving) return
    saving = true
    const rule: PolicyRule = {
      effect: effects[effectIdx], enabled: true,
      repo_key: opts.repoLabelToKey[repoLabel] ?? '*',
      service_id: opts.svcToId[svcLabel] ?? '*',
      tool_ids: [...new Set(tools.split(/[,，\s]+/).map((x) => x.trim()).filter(Boolean))],
      access: accesses[accessIdx], reason: reason.trim(),
    }
    try {
      await store.upsertPolicy(rule)
      adding = false
      toast(t('policy.rule-saved'))
    } catch (error) { formErr = String(error) } finally { saving = false }
  }

  async function toggle(rule: PolicyRule, enabled: boolean) {
    busy[rule.id!] = true
    try { await store.upsertPolicy({ ...rule, enabled }) } catch (error) { toast(String(error),'danger') } finally { delete busy[rule.id!] }
  }

  const target = (r: PolicyRule) => `${opts.repoKeyToName[r.repo_key] || r.repo_key} · ${opts.svcToName[r.service_id] || r.service_id} · ${r.access}`
  const meta = (r: PolicyRule) => [...(r.repo_key === '*' ? [t('policy.global-hint')] : []), ...(r.reason ? [r.reason] : [])].join(' · ')
</script>

<FlushCard>
  <ListCardHeader title={t('policy.rules-title')} note={t('policy.rules-note')}>
    {#snippet right()}
      {#if !adding}<Button size="sm" onclick={open}>{t('policy.add-rule')}</Button>{/if}
    {/snippet}
  </ListCardHeader>

  {#if adding}
    <div class="form">
      <div class="frow">
        <Segmented size="sm" options={['Deny', 'Approve']} bind:value={effectIdx} label={t('policy.effect')} />
        <div class="field"><span class="flabel">{t('ops.repo-label')}</span><div class="sel"><Select options={[opts.anyRepo, ...Object.keys(opts.repoLabelToKey).filter((k) => k !== opts.anyRepo)]} bind:value={repoLabel} /></div></div>
        <div class="field"><span class="flabel">{t('ops.services')}</span><div class="sel"><Select options={[opts.anySvc, ...Object.keys(opts.svcToId).filter((k) => k !== opts.anySvc)]} bind:value={svcLabel} /></div></div>
        <div class="field"><span class="flabel">{t('ops.access-mode')}</span><Segmented size="sm" options={accesses} bind:value={accessIdx} label={t('ops.access-mode')} /></div>
      </div>
      <div class="frow">
        <div class="tools"><TextInput mono bind:value={tools} placeholder={t('policy.tool-ids-placeholder')} /></div>
        <div class="reason"><TextInput bind:value={reason} placeholder={t('policy.reason-placeholder')} /></div>
      </div>
      {#if formErr}<AlertBox tone="danger" title={t('policy.save-failed')} detail={formErr} />{/if}
      <div class="fact">
        <Button size="sm" disabled={saving} onclick={() => { adding = false; formErr = '' }}>{t('ops.cancel')}</Button>
        <Button variant="primary" size="sm" disabled={saving} onclick={save}>{saving ? t('ops.saving') : t('policy.save-rule')}</Button>
      </div>
    </div>
  {/if}

  {#if rules.length === 0 && !adding}
    <div class="norules"><span>{t('policy.no-rules')}</span></div>
  {/if}
  {#each rules as rule, i (rule.id)}
    <div class="rule" class:line={i < rules.length - 1}>
      <div class="eff">
        {#if rule.effect === 'deny'}<Badge tone="danger" label="deny" />
        {:else if rule.effect === 'approve'}<Badge tone="warning" label="approve" />
        {:else if rule.effect}<Badge label={rule.effect} />{/if}
      </div>
      <div class="rtext">
        <div class="rline">
          <span class="target mono" class:off={!rule.enabled}>{target(rule)}</span>
          {#if (rule.tool_ids?.length ?? 0) > 0}<span class="tids mono">{rule.tool_ids!.join(', ')}</span>{/if}
        </div>
        {#if meta(rule)}<span class="meta ellipsis" title={meta(rule)}>{meta(rule)}</span>{/if}
      </div>
      <Toggle checked={rule.enabled} disabled={busy[rule.id!]} label={t('policy.toggle-rule', rule.id)} onchange={(v) => toggle(rule, v)} />
      <Button size="sm" disabled={busy[rule.id!]} onclick={() => (confirm = { open: true, id: rule.id! })}>{t('policy.delete')}</Button>
    </div>
  {/each}
</FlushCard>

<ConfirmDialog
  bind:open={confirm.open}
  title={t('policy.delete-confirm-title')}
  body={t('policy.delete-confirm-body', confirm.id)}
  cancelLabel={t('ops.cancel')}
  confirmLabel={t('policy.delete')}
  onconfirm={() => store.deletePolicy(confirm.id)}
/>

<style>
  .form { display: flex; flex-direction: column; width: 100%; padding: var(--sail-space-4) var(--sail-space-5); gap: var(--sail-space-3); background: var(--sail-bg-subtle); border-bottom: 1px solid var(--sail-divider); }
  .frow { display: flex; flex-wrap: wrap; align-items: center; width: 100%; gap: var(--sail-space-3); }
  .field { display: flex; align-items: center; gap: var(--sail-space-1_5); }
  .flabel { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .sel { min-width: 150px; display: flex; }
  .sel :global(.wrap) { width: 100%; }
  .tools { width: 260px; }
  .reason { flex: 1 1 180px; min-width: 180px; }
  .fact { display: flex; justify-content: flex-end; width: 100%; gap: var(--sail-space-2); }
  .norules { display: flex; width: 100%; padding: var(--sail-space-4) var(--sail-space-5); font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .rule { display: flex; align-items: center; width: 100%; padding: var(--sail-space-3) var(--sail-space-5); gap: var(--sail-space-4); }
  .rule.line { border-bottom: 1px solid var(--sail-divider); }
  .eff { display: flex; width: 72px; flex-shrink: 0; }
  .rtext { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1); }
  .rline { display: flex; align-items: center; width: 100%; gap: var(--sail-space-2); min-width: 0; }
  .target { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; flex-shrink: 0; max-width: 100%; overflow: hidden; text-overflow: ellipsis; }
  .target.off { color: var(--sail-ink-faint); }
  .tids { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .meta { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
</style>
