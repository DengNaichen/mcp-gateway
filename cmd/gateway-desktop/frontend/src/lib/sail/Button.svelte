<script lang="ts">
  import type { Snippet } from 'svelte'
  import './sail.css'
  // secondary = SailButton, primary = SailPrimaryButton, danger = SailDangerButton.
  // size 'sm' = SailControlHeightSm (28px); danger defaults to sm like the Go helper.
  let {
    variant = 'secondary',
    size,
    onclick,
    disabled = false,
    title,
    type = 'button',
    children,
  }: {
    variant?: 'secondary' | 'primary' | 'danger'
    size?: 'md' | 'sm'
    onclick?: (e: MouseEvent) => void
    disabled?: boolean
    title?: string
    type?: 'button' | 'submit'
    children?: Snippet
  } = $props()
  const sz = $derived(size ?? (variant === 'danger' ? 'sm' : 'md'))
</script>

<button
  class="btn {variant} {sz}"
  class:sail-elev-control={variant !== 'danger'}
  {type}
  {disabled}
  {title}
  {onclick}
>{@render children?.()}</button>

<style>
  .btn { display: inline-flex; align-items: center; justify-content: center; gap: 6px; height: 32px; padding: 0 12px; font-size: 12.5px; font-weight: 500; border-radius: 6px; white-space: nowrap; flex-shrink: 0; }
  .btn.sm { height: 28px; padding: 0 10px; font-size: 12px; }
  .btn:disabled { opacity: 0.5; cursor: default; }
  .btn:focus-visible { outline: 2px solid var(--sail-accent); outline-offset: 1px; }

  .secondary { background: var(--sail-bg-control); color: var(--sail-ink-body); }
  .secondary:hover:not(:disabled) { background: var(--sail-bg-hover); }
  .secondary:active:not(:disabled) { background: var(--sail-bg-muted); box-shadow: none; }
  .secondary:active:not(:disabled)::before { display: none; }
  :global(:root[data-theme="dark"]) .secondary:active:not(:disabled) { border-color: var(--sail-surface-border); }

  /* Primary has no border in Go: only the control shadow. */
  .primary { background: var(--sail-accent); color: var(--sail-on-accent); border: 0; }
  .primary::before { display: none; }
  .primary:hover:not(:disabled) { background: var(--sail-accent-hover); }
  .primary:active:not(:disabled) { background: var(--sail-accent-pressed); box-shadow: none; }

  .danger { background: var(--sail-danger-bg); color: var(--sail-danger-ink); border: 1px solid var(--sail-danger-border); font-weight: 600; font-size: 12px; }
  .danger:hover:not(:disabled) { background: var(--sail-danger-border); }
</style>
