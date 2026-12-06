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
  .alert { display: flex; flex-direction: column; width: 100%; padding: 12px 14px; gap: 4px; border-radius: 8px; background: var(--tone-bg); border: 1px solid var(--tone-border); }
  .title { font-size: 12.5px; font-weight: 600; color: var(--tone-ink); }
  .detail { font-size: 12px; line-height: 1.45; color: var(--tone-ink); user-select: text; }
</style>
