<script lang="ts">
  import Button from './Button.svelte'
  import { toneStyle, type BadgeTone } from './tone.js'
  let {
    tone = 'neutral',
    title = '',
    detail = '',
    actionLabel = '',
    actionDisabled = false,
    onaction,
  }: {
    tone?: BadgeTone
    title?: string
    detail?: string
    actionLabel?: string
    actionDisabled?: boolean
    onaction?: () => void
  } = $props()
</script>

{#if title || detail}
  <div class="alert" class:with-action={Boolean(actionLabel && onaction)} style={toneStyle(tone)}>
    <div class="copy">
      {#if title}<span class="title">{title}</span>{/if}
      {#if detail}<span class="detail">{detail}</span>{/if}
    </div>
    {#if actionLabel && onaction}
      <div class="act">
        <Button size="sm" disabled={actionDisabled} onclick={onaction}>{actionLabel}</Button>
      </div>
    {/if}
  </div>
{/if}

<style>
  .alert {
    display: flex;
    flex-direction: column;
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-4);
    gap: var(--sail-space-1);
    border-radius: var(--sail-radius-md);
    background: var(--tone-bg);
    border: 1px solid var(--tone-border);
  }
  .alert.with-action {
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
    gap: var(--sail-space-3);
  }
  .copy {
    display: flex;
    flex-direction: column;
    gap: var(--sail-space-1);
    min-width: 0;
    flex: 1 1 0;
  }
  .act { flex-shrink: 0; }
  .title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--tone-ink); }
  .detail { font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--tone-ink); user-select: text; overflow-wrap: anywhere; }
</style>
