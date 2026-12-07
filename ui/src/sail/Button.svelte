<script lang="ts">
  import type { Snippet } from 'svelte'
  import Spinner from './Spinner.svelte'
  import '../styles/sail.css'
  let {
    variant = 'secondary',
    size = 'md',
    onclick,
    disabled = false,
    loading = false,
    title,
    type = 'button',
    children,
  }: {
    variant?: 'secondary' | 'primary' | 'danger' | 'warning' | 'ghost'
    size?: 'md' | 'sm'
    onclick?: (e: MouseEvent) => void
    disabled?: boolean
    loading?: boolean
    title?: string
    type?: 'button' | 'submit'
    children?: Snippet
  } = $props()
</script>

<button
  class="btn {variant} {size}"
  class:loading
  class:sail-elev-control={variant === 'secondary' || variant === 'primary'}
  {type}
  disabled={disabled || loading}
  aria-busy={loading || undefined}
  {title}
  {onclick}
>{#if loading}<Spinner size={size === 'sm' ? 11 : 12} />{/if}{@render children?.()}</button>

<style>
  .btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: var(--sail-space-1_5);
    height: var(--sail-control-h-md);
    padding: 0 var(--sail-space-3);
    font-size: var(--sail-text-sm);
    font-weight: var(--sail-weight-medium);
    line-height: var(--sail-leading-none);
    border-radius: var(--sail-radius-sm);
    white-space: nowrap;
    flex-shrink: 0;
    transition:
      background-color var(--sail-duration-hover-out) var(--sail-ease),
      border-color var(--sail-duration-hover-out) var(--sail-ease),
      color var(--sail-duration-hover-out) var(--sail-ease),
      box-shadow var(--sail-duration-hover-out) var(--sail-ease);
  }
  .btn:hover:not(:disabled) { transition-duration: 0ms; }
  .btn.sm {
    height: var(--sail-control-h-sm);
    padding: 0 10px;
    font-size: var(--sail-text-xs);
  }
  .btn:disabled { opacity: 0.45; cursor: default; }
  .btn.loading:disabled { opacity: 0.72; }
  .btn:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }

  .secondary { background: var(--sail-bg-control); color: var(--sail-ink-strong); }
  .secondary:hover:not(:disabled) { background: var(--sail-bg-hover); }
  .secondary:active:not(:disabled) { background: var(--sail-bg-muted); box-shadow: none; }
  .secondary:active:not(:disabled)::before { display: none; }
  :global(:root[data-theme="dark"]) .secondary:active:not(:disabled) { border-color: var(--sail-surface-border); }

  .primary { background: var(--sail-accent); color: var(--sail-on-accent); border: 0; }
  .primary::before { display: none; }
  .primary:hover:not(:disabled) { background: var(--sail-accent-hover); }
  .primary:active:not(:disabled) { background: var(--sail-accent-pressed); box-shadow: none; }
  .primary.loading :global(.spin) { border-color: rgba(255, 255, 255, 0.35); border-top-color: var(--sail-on-accent); }

  .danger {
    background: var(--sail-danger-bg);
    color: var(--sail-danger-ink);
    border: 1px solid var(--sail-danger-border);
  }
  .danger:hover:not(:disabled) { background: var(--sail-danger-border); }

  .warning {
    background: var(--sail-warning-bg);
    color: var(--sail-warning-ink);
    border: 1px solid var(--sail-warning-border);
  }
  .warning:hover:not(:disabled) { background: var(--sail-warning-hover); }

  .ghost {
    background: transparent;
    color: var(--sail-ink-muted);
    border: 1px solid transparent;
  }
  .ghost:hover:not(:disabled) { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .ghost:active:not(:disabled) { background: var(--sail-bg-muted); }
</style>
