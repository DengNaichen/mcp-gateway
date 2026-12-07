<script module lang="ts">
  export type MenuItem = { label: string; onchoose: () => void }
</script>

<script lang="ts">
  import '@mcp-gateway/ui/styles/sail.css'
  // ui.Menu popover / context menu, anchored at a viewport point.
  let { pos, items, align = 'left', onclose }: { pos: { x: number; y: number } | null; items: MenuItem[]; align?: 'left' | 'right'; onclose: () => void } = $props()
</script>

<svelte:window onkeydown={(e) => pos && e.key === 'Escape' && onclose()} />
{#if pos && items.length > 0}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" onclick={onclose} oncontextmenu={(e) => { e.preventDefault(); onclose() }}>
    <div class="menu sail-popover-surface" role="menu" style:top="{pos.y}px" style:left={align === 'left' ? `${pos.x}px` : undefined} style:right={align === 'right' ? `${window.innerWidth - pos.x}px` : undefined}>
      {#each items as it (it.label)}
        <button class="item" type="button" role="menuitem" onclick={() => { onclose(); it.onchoose() }}>{it.label}</button>
      {/each}
    </div>
  </div>
{/if}

<style>
  .scrim { position: fixed; inset: 0; z-index: var(--sail-z-dropdown); }
  .menu { position: fixed; min-width: 168px; max-width: 320px; padding: var(--sail-space-1); display: flex; flex-direction: column; gap: 1px; }
  .item {
    text-align: left;
    padding: var(--sail-space-1_5) var(--sail-space-3);
    border: 0;
    border-radius: var(--sail-radius-sm);
    background: transparent;
    font-size: var(--sail-text-xs);
    font-weight: var(--sail-weight-medium);
    color: var(--sail-ink-body);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    transition: background-color var(--sail-duration-fast) var(--sail-ease), color var(--sail-duration-fast) var(--sail-ease);
  }
  .item:hover { background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
  .item:focus-visible { outline: none; background: var(--sail-bg-hover); color: var(--sail-ink-strong); }
</style>
