<script lang="ts">
  import type { Snippet } from 'svelte'
  let { title, note = '', borderless = false, right }: { title: string; note?: string; borderless?: boolean; right?: Snippet } = $props()
</script>

<div class="head" class:borderless>
  <div class="left">
    <span class="title ellipsis">{title}</span>
    {#if note}<span class="note tnum ellipsis">{note}</span>{/if}
  </div>
  {#if right}<div class="right">{@render right()}</div>{/if}
</div>

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    min-height: 52px;
    padding: var(--sail-space-3) var(--sail-space-5);
    gap: var(--sail-space-3);
    border-bottom: 1px solid var(--sail-divider);
  }
  .head.borderless { border-bottom: 0; }
  .left { display: flex; align-items: baseline; flex: 1 1 0; min-width: 0; gap: var(--sail-space-2); }
  .title {
    font-size: var(--sail-text-md);
    font-weight: var(--sail-weight-semibold);
    letter-spacing: var(--sail-tracking-title);
    color: var(--sail-ink-strong);
  }
  .note { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); }
  .right { display: flex; align-items: center; flex-shrink: 0; gap: var(--sail-space-2); }
</style>
