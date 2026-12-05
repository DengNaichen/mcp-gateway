<script module lang="ts">
  export type MenuItem = { label: string; onchoose: () => void }
</script>

<script lang="ts">
  // ui.Menu popover / context menu, anchored at a viewport point.
  let { pos, items, align = 'left', onclose }: { pos: { x: number; y: number } | null; items: MenuItem[]; align?: 'left' | 'right'; onclose: () => void } = $props()
</script>

<svelte:window onkeydown={(e) => pos && e.key === 'Escape' && onclose()} />
{#if pos && items.length > 0}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" onclick={onclose} oncontextmenu={(e) => { e.preventDefault(); onclose() }}>
    <div class="menu sail-elev-card" role="menu" style:top="{pos.y}px" style:left={align === 'left' ? `${pos.x}px` : undefined} style:right={align === 'right' ? `${window.innerWidth - pos.x}px` : undefined}>
      {#each items as it (it.label)}
        <button class="item" type="button" role="menuitem" onclick={() => { onclose(); it.onchoose() }}>{it.label}</button>
      {/each}
    </div>
  </div>
{/if}

<style>
  .scrim { position: fixed; inset: 0; z-index: 90; }
  .menu { position: fixed; min-width: 168px; max-width: 320px; padding: 4px; border-radius: 8px; background: var(--sail-bg-surface); box-shadow: var(--sail-floating-shadow); display: flex; flex-direction: column; gap: 1px; }
  .item { text-align: left; padding: 6px 10px; border: 0; border-radius: 5px; background: transparent; font-size: 12.5px; color: var(--sail-ink-body); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .item:hover { background: var(--sail-bg-hover); }
</style>
