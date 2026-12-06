<script lang="ts">
  // renderReadinessActionBanner (services/service_readiness.go).
  import { t } from '$lib/i18n'
  import { Button, colorsForTone } from '$lib/sail'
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
        <span class="pri"><Button variant="primary" disabled={busy} onclick={onswitch}>{t('readiness.action.switch_oauth')}</Button></span>
      {/if}
      {#if showAction}
        {#if primaryAction}
          <span class="pri"><Button variant="primary" disabled={busy} onclick={onaction}>{r.alertActionLabel}</Button></span>
        {:else}
          <Button size="sm" disabled={busy} onclick={onaction}>{r.alertActionLabel}</Button>
        {/if}
      {/if}
    </div>
  </div>
{/if}

<style>
  .banner { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 12px 16px; gap: 14px; border-radius: 8px; border: 1px solid; }
  .text { display: flex; flex-direction: column; flex: 1 1 0; min-width: 0; gap: 4px; }
  .title { font-size: 12.5px; font-weight: 600; user-select: text; }
  .detail { font-size: 12px; line-height: 1.45; user-select: text; overflow-wrap: anywhere; }
  .acts { display: flex; align-items: center; flex-shrink: 0; gap: 8px; }
  .pri :global(.btn) { height: auto; padding: 5px 11px; font-size: 12px; }
</style>
