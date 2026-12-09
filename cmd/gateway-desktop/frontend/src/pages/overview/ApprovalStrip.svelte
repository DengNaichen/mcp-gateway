<script lang="ts">
  // renderOverviewApprovalStrip: absent when nothing waits.
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { route } from '@mcp-gateway/ui/core/router.svelte'
  import type { Approval } from '$data/types'
  import { Button, StatusDot } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
  import { approvalSourceLine, approvalTTLLabel } from '../logs/parse'

  import { deadlineClock } from '../logs/deadline-clock.svelte'

  let { latest, total }: { latest: Approval | undefined; total: number } = $props()
  const clock = deadlineClock(() => Boolean(latest?.pending_expires_at))
</script>

{#if total > 0}
  <div class="strip sail-elev-card">
    <StatusDot color="var(--sail-warning-ink)" />
    <span class="title tnum">{t('approval.strip-title', total)}</span>
    {#if latest}
      <span class="src mono">{approvalSourceLine(latest)}</span>
      <span class="ttl tnum">{approvalTTLLabel(latest, clock())}</span>
    {/if}
    <Button variant="primary" size="sm" onclick={() => route.go(latest ? `/app/logs/approval/${latest.id}` : '/app/logs')}>{t('approval.strip-go')}</Button>
  </div>
{/if}

<style>
  .strip {
    display: flex;
    align-items: center;
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-3);
    border-radius: var(--sail-radius-lg);
    background: var(--sail-bg-surface);
  }
  .title { flex-shrink: 0; font-size: var(--sail-text-sm); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); white-space: nowrap; }
  .src { flex: 1 1 0; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--sail-text-xs); color: var(--sail-ink-body); }
  .ttl { flex-shrink: 0; font-size: var(--sail-text-xs); color: var(--sail-warning-ink); white-space: nowrap; }
</style>
