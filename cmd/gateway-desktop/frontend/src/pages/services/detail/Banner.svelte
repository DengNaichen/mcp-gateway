<script lang="ts">
  // renderReadinessActionBanner (services/service_readiness.go).
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button, colorsForTone } from '@mcp-gateway/ui/sail'
  import type { Readiness } from './model'

  let { readiness: r, busy, onaction, onswitch }: { readiness: Readiness; busy: boolean; onaction: () => void; onswitch: () => void } = $props()
  const tc = $derived(colorsForTone(r.alertTone))
  const showAction = $derived(r.alertAction !== 'none' && r.alertActionLabel !== '')
  const primaryAction = $derived(r.alertTone === 'danger' && !r.oauthUpgrade)
</script>

{#if r.alertTitle || r.alertDetail}
  <div class="banner" style:background={tc.bg} style:border-color={tc.border}>
    <div class="text">
      {#if r.alertTitle}<span class="title" style:color={tc.ink}>{r.alertTitle}</span>{/if}
      {#if r.alertDetail}<span class="detail" style:color={tc.ink}>{r.alertDetail}</span>{/if}
    </div>
    <div class="acts">
      {#if r.oauthUpgrade}
        <Button variant="primary" size="sm" disabled={busy} onclick={onswitch}>{t('readiness.action.switch_oauth')}</Button>
      {/if}
      {#if showAction}
        {#if primaryAction}
          <Button variant="primary" size="sm" disabled={busy} onclick={onaction}>{r.alertActionLabel}</Button>
        {:else}
          <Button size="sm" disabled={busy} onclick={onaction}>{r.alertActionLabel}</Button>
        {/if}
      {/if}
    </div>
  </div>
{/if}

<style>
  .banner { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: var(--sail-space-3) var(--sail-space-4); gap: var(--sail-space-4); border-radius: var(--sail-radius-md); border: 1px solid; }
  .text { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: var(--sail-space-1); }
  .title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); user-select: text; }
  .detail { font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); user-select: text; overflow-wrap: anywhere; }
  .acts { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-2); }
</style>
