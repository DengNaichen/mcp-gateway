<script lang="ts">
  import type { Snippet } from 'svelte'
  import { toneStyle, type BadgeTone } from './tone'
  // dot = SailBadgeDot (leading status dot, 8px side padding, 5px gap).
  let { tone = 'neutral', dot = false, label, children }: { tone?: BadgeTone; dot?: boolean; label?: string; children?: Snippet } = $props()
</script>

<span class="badge" class:dot style={toneStyle(tone)}>
  {#if dot}<span class="d"></span>{/if}
  <span class="text">{#if label !== undefined}{label}{:else}{@render children?.()}{/if}</span>
</span>

<style>
  .badge { display: inline-flex; align-items: center; padding: 2px 7px; gap: 4px; border-radius: 999px; background: var(--tone-bg); border: 1px solid var(--tone-border); white-space: nowrap; }
  .badge.dot { padding: 2px 8px; gap: 5px; }
  .d { width: 6px; height: 6px; border-radius: 999px; background: var(--tone-ink); flex-shrink: 0; }
  .text { font-size: 11px; font-weight: 600; line-height: 1.45; color: var(--tone-ink); }
</style>
