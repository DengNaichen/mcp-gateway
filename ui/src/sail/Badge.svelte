<script lang="ts">
  import type { Snippet } from 'svelte'
  import { toneStyle, type BadgeTone } from './tone.js'
  let { tone = 'neutral', dot = false, label, children }: { tone?: BadgeTone; dot?: boolean; label?: string; children?: Snippet } = $props()
</script>

<span class="badge" class:dot style={toneStyle(tone)}>
  {#if dot}<span class="d"></span>{/if}
  <span class="text">{#if label !== undefined}{label}{:else}{@render children?.()}{/if}</span>
</span>

<style>
  .badge {
    display: inline-flex;
    align-items: center;
    padding: 2px var(--sail-space-2);
    gap: var(--sail-space-1);
    border-radius: var(--sail-radius-pill);
    background: var(--tone-bg);
    border: 1px solid var(--tone-border);
    white-space: nowrap;
  }
  .badge.dot { gap: var(--sail-space-1_5); }
  .d { width: 6px; height: 6px; border-radius: var(--sail-radius-pill); background: var(--tone-ink); flex-shrink: 0; }
  .text {
    font-size: var(--sail-text-2xs);
    font-weight: var(--sail-weight-medium);
    line-height: 1.4;
    color: var(--tone-ink);
  }
</style>
