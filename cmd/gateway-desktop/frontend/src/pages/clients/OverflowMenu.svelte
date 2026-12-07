<script lang="ts">
  import '@mcp-gateway/ui/styles/sail.css'
  // renderMoreOverflowMenu: 28x28 "⋯" button opening a popover menu.
  // The list card clips overflow, so the menu is positioned fixed.
  export type OverflowMenuItem =
    | { separator: true }
    | { label: string; danger?: boolean; onselect: () => void }

  let { label, disabled = false, items }: { label: string; disabled?: boolean; items: OverflowMenuItem[] } = $props()
  let open = $state(false)
  let pos = $state({ top: 0, right: 0 })
  let btn: HTMLButtonElement

  function toggle() {
    if (open) return (open = false)
    const r = btn.getBoundingClientRect()
    pos = { top: r.bottom + 4, right: window.innerWidth - r.right }
    open = true
  }
  function choose(fn: () => void) {
    open = false
    fn()
  }
</script>

<svelte:window onclick={(e) => open && !btn.contains(e.target as Node) && (open = false)} onkeydown={(e) => open && e.key === 'Escape' && (open = false)} />

<button class="more" class:on={open} bind:this={btn} type="button" aria-label={label} aria-haspopup="menu" aria-expanded={open} title={label} {disabled} onclick={toggle}>⋯</button>
{#if open}
  <div class="menu sail-popover-surface" role="menu" style:top="{pos.top}px" style:right="{pos.right}px">
    {#each items as item, idx ('separator' in item ? `sep-${idx}` : item.label)}
      {#if 'separator' in item}
        <div class="sep" role="separator"></div>
      {:else}
        <button class="item" class:danger={item.danger} type="button" role="menuitem" onclick={() => choose(item.onselect)}>{item.label}</button>
      {/if}
    {/each}
  </div>
{/if}

<style>
  .more {
    display: inline-flex;
    padding: 0;
    align-items: center;
    justify-content: center;
    width: var(--sail-control-h-sm);
    height: var(--sail-control-h-sm);
    border-radius: var(--sail-radius-sm);
    background: transparent;
    font-size: var(--sail-text-lg);
    line-height: var(--sail-leading-none);
    color: var(--sail-ink-muted);
    flex-shrink: 0;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .more:hover:not(:disabled), .more.on { background: var(--sail-bg-muted); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .more:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .more:disabled { opacity: 0.45; cursor: default; }
  .menu { position: fixed; z-index: var(--sail-z-dropdown); min-width: 168px; padding: var(--sail-space-1); display: flex; flex-direction: column; }
  .sep { height: 1px; background: var(--sail-divider); margin: var(--sail-space-1) 0; }
  .item {
    padding: var(--sail-space-1_5) var(--sail-space-3);
    border-radius: var(--sail-radius-sm);
    background: transparent;
    text-align: left;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-body);
    white-space: nowrap;
    transition: background-color var(--sail-duration-hover-out) var(--sail-ease), color var(--sail-duration-hover-out) var(--sail-ease);
  }
  .item:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); transition-duration: 0ms; }
  .item:focus-visible { outline: none; background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .item.danger { color: var(--sail-danger-ink); }
  .item.danger:hover, .item.danger:focus-visible { background: var(--sail-danger-bg); color: var(--sail-danger-ink); }
</style>
