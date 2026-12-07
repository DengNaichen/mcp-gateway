<script lang="ts">
  let {
    checked = $bindable(false),
    disabled = false,
    label = '',
    text = '',
    title = '',
    onchange,
  }: {
    checked?: boolean
    disabled?: boolean
    label?: string
    text?: string
    title?: string
    onchange?: (v: boolean) => void
  } = $props()

  function toggle() {
    if (disabled) return
    const next = !checked
    if (onchange) onchange(next)
    else checked = next
  }
</script>

{#if text}
  <button
    class="cb-wrap"
    class:disabled
    type="button"
    role="checkbox"
    aria-checked={checked}
    {disabled}
    title={title || undefined}
    onclick={toggle}
  >
    <span class="cb" class:on={checked}>
      {#if checked}
        <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m3.5 8.5 3 3 6-7" /></svg>
      {/if}
    </span>
    <span class="cb-text">{text}</span>
  </button>
{:else}
  <button
    class="cb"
    class:on={checked}
    type="button"
    role="checkbox"
    aria-checked={checked}
    aria-label={label || undefined}
    title={title || undefined}
    {disabled}
    onclick={toggle}
  >
    {#if checked}
      <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m3.5 8.5 3 3 6-7" /></svg>
    {/if}
  </button>
{/if}

<style>
  .cb-wrap {
    display: inline-flex;
    align-items: center;
    gap: var(--sail-space-2);
    padding: 2px 0;
    border-radius: var(--sail-radius-xs);
    color: var(--sail-ink-body);
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    white-space: nowrap;
  }
  .cb-wrap.disabled { opacity: 0.45; cursor: default; }
  .cb-wrap:focus-visible { outline: none; }
  .cb-wrap:focus-visible .cb { box-shadow: var(--sail-focus-ring-shadow); border-color: var(--sail-accent); }
  .cb-wrap:hover:not(.disabled) .cb:not(.on) { border-color: var(--sail-accent); }
  .cb-text { user-select: none; }

  .cb {
    width: 16px;
    height: 16px;
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    border-radius: var(--sail-radius-xs);
    border: 1px solid var(--sail-border-strong);
    background: var(--sail-bg-control);
    color: var(--sail-on-accent);
    transition:
      background-color var(--sail-duration-fast) var(--sail-ease),
      border-color var(--sail-duration-fast) var(--sail-ease),
      box-shadow var(--sail-duration-fast) var(--sail-ease);
  }
  button.cb:hover:not(:disabled) { border-color: var(--sail-accent); }
  .cb.on { background: var(--sail-accent); border-color: var(--sail-accent); }
  button.cb:disabled { opacity: 0.45; cursor: default; }
  button.cb:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); border-color: var(--sail-accent); }
</style>
