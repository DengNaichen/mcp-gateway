<script lang="ts">
  import Button from './Button.svelte'
  let { title, description = '', actionLabel = '', onaction }: { title: string; description?: string; actionLabel?: string; onaction?: () => void } = $props()
</script>

<div class="empty">
  <span class="title">{title}</span>
  {#if description}<span class="desc">{description}</span>{/if}
  {#if actionLabel && onaction}
    <div class="act"><Button variant="primary" onclick={onaction}>{actionLabel}</Button></div>
  {/if}
</div>

<style>
  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    width: 100%;
    padding: var(--sail-space-8) var(--sail-space-6);
    gap: var(--sail-space-2);
    border-radius: var(--sail-radius-md);
    background: var(--sail-bg-subtle);
  }
  .title { font-size: var(--sail-text-sm); font-weight: var(--sail-weight-medium); color: var(--sail-ink-strong); }
  .desc {
    font-size: var(--sail-text-xs);
    line-height: var(--sail-leading-normal);
    color: var(--sail-ink-muted);
    text-align: center;
    max-width: 440px;
  }
  .act { margin-top: var(--sail-space-2); }
</style>
