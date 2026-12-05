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
  .empty { display: flex; flex-direction: column; align-items: center; width: 100%; padding: 32px 24px; gap: 8px; border-radius: 8px; background: var(--sail-bg-subtle); }
  .title { font-size: 14px; font-weight: 600; color: var(--sail-ink-strong); }
  .desc { font-size: 12.5px; line-height: 1.5; color: var(--sail-ink-muted); text-align: center; max-width: 440px; }
  .act { margin-top: 6px; }
</style>
