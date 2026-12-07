<script lang="ts">
  import type { Snippet } from 'svelte'
  import '../styles/sail.css'

  let {
    value = $bindable(''),
    placeholder = '',
    size = 'md',
    clearable = false,
    clearLabel = 'Clear',
    onclear,
    oninput,
    onkeydown,
    right,
  }: {
    value?: string
    placeholder?: string
    size?: 'md' | 'lg'
    clearable?: boolean
    clearLabel?: string
    onclear?: () => void
    oninput?: (e: Event) => void
    onkeydown?: (e: KeyboardEvent) => void
    right?: Snippet
  } = $props()

  function clear() {
    value = ''
    onclear?.()
  }
</script>

<label class="field {size}" class:sail-elev-card={size === 'lg'}>
  <svg viewBox="0 0 24 24" width={size === 'lg' ? 15 : 14} height={size === 'lg' ? 15 : 14} fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <circle cx="11" cy="11" r="8" />
    <path d="m21 21-4.3-4.3" />
  </svg>
  <input type="text" {placeholder} bind:value {oninput} {onkeydown} />
  {#if clearable && value}
    <button type="button" class="clear" aria-label={clearLabel} onclick={clear}>×</button>
  {/if}
  {#if right}<div class="right">{@render right()}</div>{/if}
</label>

<style>
  .field {
    display: flex;
    align-items: center;
    width: 100%;
    height: var(--sail-control-h-md);
    padding: 0 var(--sail-space-3);
    gap: var(--sail-space-2);
    border-radius: var(--sail-radius-sm);
    background: var(--sail-bg-control);
    border: 1px solid var(--sail-border);
    color: var(--sail-ink-faint);
    transition:
      border-color var(--sail-duration-fast) var(--sail-ease),
      box-shadow var(--sail-duration-fast) var(--sail-ease);
  }
  .field.lg {
    height: var(--sail-control-h-lg);
    padding: 0 var(--sail-space-3);
    border-radius: var(--sail-radius-md);
    background: var(--sail-bg-surface);
  }
  .field:hover:not(:focus-within) { border-color: var(--sail-border-strong); }
  .field:focus-within { border-color: var(--sail-accent); box-shadow: var(--sail-focus-ring-shadow); }
  svg { flex-shrink: 0; }
  input {
    flex: 1 1 0;
    min-width: 0;
    height: 100%;
    padding: 0;
    border: 0;
    outline: none;
    background: transparent;
    font-size: var(--sail-text-sm);
    color: var(--sail-ink-strong);
  }
  input::placeholder { color: var(--sail-ink-faint); }
  .clear {
    width: 20px;
    height: 20px;
    border-radius: var(--sail-radius-pill);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--sail-ink-muted);
    font-size: var(--sail-text-md);
    line-height: var(--sail-leading-none);
    flex-shrink: 0;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .clear:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .right { display: inline-flex; align-items: center; flex-shrink: 0; }
</style>
