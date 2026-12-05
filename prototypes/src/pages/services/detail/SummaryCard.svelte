<script lang="ts">
  // renderServiceDetailSummaryCard + renderServiceDetailMetrics.
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import { Badge, Button, Card, DescriptionDetail, QuietStatus } from '$lib/sail'
  import { isCLI, isStdio, targetText, toolCounts } from './model'
  import { type View } from './store.svelte'

  let { v }: { v: View } = $props()
  const s = $derived(v.server)
  const r = $derived(v.readiness)
  const counts = $derived(toolCounts(v.tools))
  const target = $derived(targetText(s))
  const targetLabel = $derived(isCLI(s) ? t('services.cli.command_label') : isStdio(s) ? t('services.field.command') : t('services.field.endpoint'))
  const sha = $derived((s.command_sha256 ?? '').trim().toLowerCase())

  function copy(text: string, msg: string) {
    void navigator.clipboard?.writeText(text)
    toast(msg)
  }
</script>

<Card>
  {#if s.description.trim() !== ''}
    <DescriptionDetail raw={s.description} />
    <div class="hr"></div>
  {/if}

  <div class="row">
    <div class="left">
      <div class="col">
        <span class="lbl">{t('services.field.service_id')}</span>
        <span class="mono val">{s.id}</span>
      </div>
      <div class="col target">
        <span class="lbl">{targetLabel}</span>
        <div class="trow">
          <span class="mono val ellipsis" title={target}>{target}</span>
          <span class="mini"><Button size="sm" onclick={() => copy(target, t('services.toast.endpoint_copied'))}>{t('common.copy')}</Button></span>
        </div>
      </div>
      {#if isCLI(s)}
        <div class="col">
          <span class="lbl">SHA-256</span>
          <div class="trow">
            {#if sha === ''}
              <span class="unpinned">{t('services.cli.unpinned')}</span>
            {:else}
              <span class="mono val" title={sha}>{sha.slice(0, 12)}</span>
              <span class="mini"><Button size="sm" onclick={() => copy(sha, t('services.cli.toast_sha_copied'))}>{t('common.copy')}</Button></span>
            {/if}
          </div>
        </div>
      {/if}
    </div>

    <div class="metrics">
      {#if r.credSummary}
        <div class="col end">
          <span class="lbl">{t('services.field.credentials')}</span>
          <span class="cred" class:danger={r.credDanger}>{r.credSummary}</span>
        </div>
      {/if}
      <div class="col end">
        <span class="lbl">{t('services.field.open_tools')}</span>
        <div class="open">
          <span class="num tnum">{counts.enabled} / {counts.total}</span>
          {#if counts.writable > 0}<Badge tone="warning" label={t('common.write_badge', counts.writable)} />{/if}
        </div>
      </div>
      {#if r.checkDisplay !== 'none' && r.checkLabel}
        <div class="col end">
          <span class="lbl">{t('common.last_check')}</span>
          {#if r.checkDisplay === 'danger'}
            <Badge tone="danger" label={r.checkLabel} />
          {:else if r.checkDisplay === 'warn'}
            <Badge tone="warning" label={r.checkLabel} />
          {:else if r.checkDisplay === 'success'}
            <QuietStatus label={r.checkLabel} dotColor="var(--sail-success-ink)" textColor="var(--sail-ink-body)" />
          {:else}
            <span class="chk mono">{r.checkLabel}</span>
          {/if}
        </div>
      {/if}
    </div>
  </div>
</Card>

<style>
  .hr { width: 100%; height: 1px; background: var(--sail-divider); }
  .row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; width: 100%; gap: 24px; }
  .left { display: flex; flex-wrap: wrap; align-items: center; gap: 24px; min-width: 0; }
  .col { display: flex; flex-direction: column; gap: 3px; }
  .col.end { align-items: flex-end; }
  .col.target { min-width: 180px; max-width: 480px; }
  .lbl { font-size: 11.5px; color: var(--sail-ink-muted); }
  .mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
  .val { font-size: 12.5px; color: var(--sail-ink-strong); user-select: text; }
  .ellipsis { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .trow { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .mini :global(.btn) { height: auto; padding: 2px 7px; font-size: 11px; }
  .unpinned { font-size: 12.5px; color: var(--sail-danger-ink); white-space: nowrap; }
  .metrics { display: flex; flex-wrap: wrap; align-items: center; gap: 18px; }
  .cred { font-size: 12.5px; font-weight: 600; color: var(--sail-ink-strong); white-space: nowrap; }
  .cred.danger { color: var(--sail-danger-ink); }
  .open { display: flex; align-items: center; gap: 6px; }
  .num { font-size: 13.5px; font-weight: 600; color: var(--sail-ink-strong); }
  .chk { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
</style>
