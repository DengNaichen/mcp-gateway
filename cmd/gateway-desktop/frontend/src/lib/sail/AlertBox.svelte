<script lang="ts">
  import { toneStyle, type BadgeTone } from './tone'
  let { tone = 'neutral', title = '', detail = '' }: { tone?: BadgeTone; title?: string; detail?: string } = $props()
</script>

{#if title || detail}
  <div class="alert" style={toneStyle(tone)}>
    {#if title}<span class="title">{title}</span>{/if}
    {#if detail}<span class="detail">{detail}</span>{/if}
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
  .title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--tone-ink); }
  .detail { font-size: var(--sail-text-xs); line-height: var(--sail-leading-normal); color: var(--tone-ink); user-select: text; }
</style>
