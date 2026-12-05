<script lang="ts">
  // renderOverviewApprovalStrip: absent when nothing waits.
  import { t } from '$lib/i18n'
  import { route } from '$lib/router.svelte'
  import type { Approval } from '$lib/mock/types'
  import { Button, StatusDot } from '$lib/sail'
  import '$lib/sail/sail.css'
  import { approvalSourceLine, approvalTTLLabel } from '../logs/parse'

  let { pending, now }: { pending: Approval[]; now: number } = $props()
  const latest = $derived(pending[0])
</script>

{#if latest}
  <div class="strip sail-elev-card">
    <StatusDot color="var(--sail-warning-ink)" />
    <span class="title">{t('approval.strip-title', pending.length)}</span>
    <span class="src mono">{approvalSourceLine(latest)}</span>
    <span class="ttl">{approvalTTLLabel(latest, now)}</span>
    <Button variant="primary" size="sm" onclick={() => route.go(`/app/logs/approval/${latest.id}`)}>{t('approval.strip-go')}</Button>
  </div>
{/if}

<style>
  .strip { display: flex; align-items: center; width: 100%; padding: 12px 16px; gap: 12px; border-radius: 10px; background: var(--sail-bg-surface); }
  .title { flex-shrink: 0; font-size: 13px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; }
  .src { flex: 1 1 0; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12px; color: var(--sail-ink-body); }
  .ttl { flex-shrink: 0; font-size: 12px; font-variant-numeric: tabular-nums; color: var(--sail-warning-ink); white-space: nowrap; }
</style>
