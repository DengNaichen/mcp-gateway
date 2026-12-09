<script lang="ts">
  // renderLogsApprovalQueue: pending approvals above the ledger, with inline approve / deny.
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import type { Approval } from '$data/types'
  import { Button, ListCardHeader, StatusDot, SubtleCard, CodeBlock, KeyValueRow, TextInput } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import PolicyEffect from './PolicyEffect.svelte'
  import { deadlineClock } from './deadline-clock.svelte'
  import { approvalBlock, approvalExpired, approvalSourceLine, approvalTTLLabel } from './parse'
  import { logsState as st, DECISION_APPROVE_IDX } from './state.svelte'

  let { pending, onDecide }: { pending: Approval[]; onDecide: (a: Approval, approve: boolean) => Promise<void> } = $props()

  const clock = deadlineClock(() => pending.some(a => Boolean(a.pending_expires_at)))
  const now = $derived(clock())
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
        <TextInput placeholder={t('approval.note-placeholder')} disabled={deciding || block !== ''} bind:value={() => st.notes[selected.id] ?? '', (v) => (st.notes[selected.id] = v)} />
      </div>

      <div class="actions">
        <Button variant="primary" disabled={deciding || block !== ''} onclick={() => submit(selected, true)}>{t('approval.approve')}</Button>
        <Button variant="danger" disabled={deciding || block !== ''} onclick={() => submit(selected, false)}>{t('approval.deny')}</Button>
      </div>
    </div>
  </div>
{/if}

<style>
  .empty { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .split { display: flex; align-items: flex-start; width: 100%; gap: var(--sail-space-5); }
  .list { display: flex; flex-direction: column; width: 376px; flex-shrink: 0; border-radius: var(--sail-radius-lg); background: var(--sail-bg-surface); overflow: hidden; }
  .row {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-1);
    border: 0;
    border-bottom: 1px solid var(--sail-divider);
    background: transparent;
    text-align: left;
    cursor: pointer;
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .row.last { border-bottom: 0; }
  .row.sel { background: var(--sail-bg-hover); box-shadow: inset 2px 0 0 var(--sail-accent); }
  .row:hover:not(.sel) { background: var(--sail-bg-hover); }
  .row:focus-visible { outline: none; box-shadow: inset 0 0 0 2px var(--sail-focus-ring); }
  .top { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .src { display: flex; align-items: center; gap: var(--sail-space-1_5); min-width: 0; }
  .source { font-size: var(--sail-text-2xs); color: var(--sail-ink-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .ttl { font-size: var(--sail-text-2xs); font-variant-numeric: tabular-nums; color: var(--sail-warning-ink); flex-shrink: 0; white-space: nowrap; }
  .ttl.expired, .rttl.expired { color: var(--sail-danger-ink); }
  .title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .title.sel { color: var(--sail-ink-strong); }

  .review { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; padding: var(--sail-space-5); gap: var(--sail-space-4); border-radius: var(--sail-radius-lg); background: var(--sail-bg-surface); }
  .rhead { display: flex; align-items: center; justify-content: space-between; width: 100%; gap: var(--sail-space-2); }
  .rl { display: flex; align-items: center; gap: var(--sail-space-2); min-width: 0; }
  .rtitle { font-size: var(--sail-text-lg); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); white-space: nowrap; }
  .rid { font-size: var(--sail-text-2xs); color: var(--sail-ink-faint); user-select: text; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .rttl { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-medium); font-variant-numeric: tabular-nums; color: var(--sail-warning-ink); flex-shrink: 0; white-space: nowrap; }
  .summary { font-size: var(--sail-text-sm); line-height: var(--sail-leading-normal); color: var(--sail-ink-strong); user-select: text; overflow-wrap: anywhere; }
  .sub { font-size: var(--sail-text-2xs); font-weight: var(--sail-weight-medium); letter-spacing: var(--sail-tracking-eyebrow); color: var(--sail-ink-muted); }
  .hint { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .note { display: flex; flex-direction: column; width: 100%; gap: var(--sail-space-1_5); }
  .nl { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .actions { display: flex; align-items: center; gap: var(--sail-space-2); }
</style>
