<script lang="ts">
  // renderLogsApprovalQueue: pending approvals above the ledger, with inline approve / deny.
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import type { Approval } from '$data/types'
  import { Button, ListCardHeader, StatusDot, SubtleCard, CodeBlock, KeyValueRow } from '$lib/sail'
  import '$lib/sail/sail.css'
  import PolicyEffect from './PolicyEffect.svelte'
  import { approvalBlock, approvalExpired, approvalSourceLine, approvalTTLLabel } from './parse'
  import { logsState as st, DECISION_APPROVE_IDX } from './state.svelte'

  let { pending, now, onDecide }: { pending: Approval[]; now: number; onDecide: (a: Approval, approve: boolean) => Promise<void> } = $props()

  let deciding = $state(false)
  async function submit(row: Approval, approve: boolean) {
    if (deciding) return
    deciding = true
    try { await onDecide(row, approve) } finally { deciding = false }
  }
  const selected = $derived(pending.find((a) => a.id === st.approvalSelected) ?? pending[0])
  const block = $derived(selected ? approvalBlock(selected, now) : '')
  const rows = $derived.by(() => {
    const a = selected
    if (!a) return []
    let repo = a.repo_name
    if (a.repo_id && a.repo_id !== repo) repo = `${repo} (${a.repo_id})`.trim()
    return [
      ['agent', a.agent], ['repo', repo], ['service_id', a.service_id], ['action', a.action], ['rule_id', a.rule_id],
      ['reason', a.reason], ['created_at', a.created_at], ['pending_expires_at', a.pending_expires_at],
    ].filter(([, v]) => v)
  })
</script>

{#if pending.length === 0}
  {#if st.decisionIdx === DECISION_APPROVE_IDX}
    <span class="empty">{t('approval.queue-empty')}</span>
  {/if}
{:else if selected}
  <div class="split">
    <div class="list sail-elev-card">
      <ListCardHeader title={t('approval.queue-title')} note={t('approval.queue-count', pending.length)} />
      {#each pending as a, i (a.id)}
        {@const sel = a.id === selected.id}
        <button class="row" class:sel class:last={i === pending.length - 1} type="button" onclick={() => (st.approvalSelected = a.id)}>
          <div class="top">
            <div class="src">
              <StatusDot color="var(--sail-warning-ink)" />
              <span class="source mono">{approvalSourceLine(a)}</span>
            </div>
            <span class="ttl" class:expired={approvalExpired(a, now)}>{approvalTTLLabel(a, now)}</span>
          </div>
          <span class="title" class:sel>{a.summary || a.action}</span>
        </button>
      {/each}
    </div>

    <div class="review sail-elev-card">
      <div class="rhead">
        <div class="rl">
          <PolicyEffect effect="approve" />
          <span class="rtitle">{t('approval.review-title')}</span>
          <span class="rid mono">{selected.id}</span>
        </div>
        <span class="rttl" class:expired={approvalExpired(selected, now)}>{approvalTTLLabel(selected, now)}</span>
      </div>

      {#if selected.summary}<span class="summary">{selected.summary}</span>{/if}
      {#if selected.args_redacted.trim()}
        <CodeBlock title={t('approval.args')} code={selected.args_redacted.trim()} onCopied={() => toast(t('approval.args-copied'))} />
      {/if}

      <SubtleCard>
        <span class="sub">{t('approval.source')}</span>
        {#each rows as [k, v] (k)}<KeyValueRow key={k} value={v} mono />{/each}
      </SubtleCard>

      <span class="hint">{t('approval.local-mode-hint')}</span>
      {#if block}<span class="hint">{block}</span>{/if}

      <div class="note">
        <span class="nl">{t('approval.note-label')}</span>
        <input class="input" placeholder={t('approval.note-placeholder')} disabled={deciding || block !== ''} bind:value={st.notes[selected.id]} />
      </div>

      <div class="actions">
        <Button variant="primary" disabled={deciding || block !== ''} onclick={() => submit(selected, true)}>{t('approval.approve')}</Button>
        <Button variant="danger" disabled={deciding || block !== ''} onclick={() => submit(selected, false)}>{t('approval.deny')}</Button>
      </div>
    </div>
  </div>
{/if}

<style>
  .empty { font-size: 12.5px; color: var(--sail-ink-muted); }
  .split { display: flex; align-items: flex-start; width: 100%; gap: 22px; }
  .list { display: flex; flex-direction: column; width: 376px; flex-shrink: 0; border-radius: 10px; background: var(--sail-bg-surface); overflow: hidden; }
  .row { display: flex; flex-direction: column; align-items: stretch; width: 100%; padding: 12px 18px; gap: 5px; border: 0; border-bottom: 1px solid var(--sail-divider); background: var(--sail-bg-surface); text-align: left; cursor: pointer; }
  .row.last { border-bottom: 0; }
  .row.sel { background: var(--sail-accent-soft); }
  .row:hover:not(.sel) { background: var(--sail-bg-hover); }
  .top { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .src { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .source { font-size: 11.5px; color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .ttl { font-size: 11px; font-variant-numeric: tabular-nums; color: var(--sail-warning-ink); flex-shrink: 0; white-space: nowrap; }
  .ttl.expired, .rttl.expired { color: var(--sail-danger-ink); }
  .title { font-size: 13px; font-weight: 500; color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .title.sel { color: var(--sail-accent); }

  .review { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; padding: 20px 22px; gap: 16px; border-radius: 10px; background: var(--sail-bg-surface); }
  .rhead { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: 8px; }
  .rl { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .rtitle { font-size: 15px; font-weight: 700; color: var(--sail-ink-strong); white-space: nowrap; }
  .rid { font-size: 11.5px; color: var(--sail-ink-faint); user-select: text; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .rttl { font-size: 12.5px; font-weight: 600; font-variant-numeric: tabular-nums; color: var(--sail-warning-ink); flex-shrink: 0; white-space: nowrap; }
  .summary { font-size: 13.5px; line-height: 1.5; color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .sub { font-size: 12px; font-weight: 600; color: var(--sail-ink-muted); }
  .hint { font-size: 12.5px; color: var(--sail-ink-muted); }
  .note { display: flex; flex-direction: column; width: 100%; gap: 6px; }
  .nl { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .input { width: 100%; height: 32px; padding: 0 10px; font-size: 12.5px; border-radius: 6px; background: var(--sail-bg-control); border: 1px solid var(--sail-border); color: var(--sail-ink-body); outline: none; }
  .input::placeholder { color: var(--sail-ink-faint); }
  .input:focus { border-color: var(--sail-accent); box-shadow: 0 0 0 2px var(--sail-accent-soft); }
  .input:disabled { opacity: 0.5; }
  .actions { display: flex; align-items: center; gap: 10px; }
</style>
