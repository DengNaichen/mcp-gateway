<script lang="ts">
  // ui.Checkbox: 16px box, accent fill when checked.
  let { checked = false, disabled = false, label = '', title = '', onchange }: { checked?: boolean; disabled?: boolean; label?: string; title?: string; onchange?: (v: boolean) => void } = $props()
</script>

<button class="cb" class:on={checked} type="button" role="checkbox" aria-checked={checked} aria-label={label || undefined} title={title || undefined} {disabled} onclick={() => onchange?.(!checked)}>
  {#if checked}
    <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m3.5 8.5 3 3 6-7" /></svg>
  {/if}
</button>

<style>
  .cb { width: 16px; height: 16px; padding: 0; display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0; border-radius: 4px; border: 1px solid var(--sail-border-strong); background: var(--sail-bg-control); color: var(--sail-on-accent); }
  .cb:hover:not(:disabled) { border-color: var(--sail-accent); }
  .cb.on { background: var(--sail-accent); border-color: var(--sail-accent); }
  .cb:disabled { opacity: 0.5; cursor: default; }
  .cb:focus-visible { outline: 2px solid var(--sail-accent); outline-offset: 2px; }
</style>
