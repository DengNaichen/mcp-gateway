<script lang="ts">
  // renderMoreOverflowMenu: 28x28 "⋯" button opening a popover menu.
  // The list card clips overflow, so the menu is positioned fixed.
  let { label, disabled = false, items }: { label: string; disabled?: boolean; items: { label: string; onselect: () => void }[] } = $props()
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
  <div class="menu" role="menu" style:top="{pos.top}px" style:right="{pos.right}px">
    {#each items as item (item.label)}
      <button class="item" type="button" role="menuitem" onclick={() => choose(item.onselect)}>{item.label}</button>
    {/each}
  </div>
{/if}

<style>
  .more { display: inline-flex; padding: 0; align-items: center; justify-content: center; width: 28px; height: 28px; border-radius: 6px; background: transparent; font-size: 18px; line-height: 1; color: var(--sail-ink-muted); flex-shrink: 0; }
  .more:hover:not(:disabled), .more.on { background: var(--sail-bg-muted); }
  .more:disabled { opacity: 0.5; cursor: default; }
  .menu { position: fixed; z-index: 200; min-width: 168px; padding: 4px; display: flex; flex-direction: column; border-radius: 8px; background: var(--sail-bg-surface); border: 1px solid var(--sail-border); box-shadow: var(--sail-floating-shadow); }
  .item { padding: 7px 10px; border-radius: 5px; background: transparent; text-align: left; font-size: 12.5px; color: var(--sail-ink-body); white-space: nowrap; }
  .item:hover { background: var(--sail-bg-muted); color: var(--sail-ink-strong); }
</style>
