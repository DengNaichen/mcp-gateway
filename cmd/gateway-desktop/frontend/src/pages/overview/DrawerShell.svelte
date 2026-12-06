<script lang="ts">
  // ovRenderSlideDrawerShell: header / scrolling body / footer inside the shared right-side Drawer.
  import type { Snippet } from 'svelte'
  import { t } from '$lib/i18n'
  import { Button, Drawer } from '$lib/sail'
  import '$lib/sail/sail.css'
  import { ov } from './state.svelte'

  let { header, body, actions }: { header: Snippet; body: Snippet; actions?: Snippet } = $props()
</script>

<Drawer bind:open={ov.drawerOpen}>
  <div class="head">
    <div class="title">{@render header()}</div>
    <Button size="sm" onclick={() => (ov.drawerOpen = false)}>{t('common.close')}</Button>
  </div>
  <div class="body">{@render body()}</div>
  <div class="foot">
    <span class="hint">{t('overview.drawer.esc_hint')}</span>
    {#if actions}<div class="acts">{@render actions()}</div>{/if}
  </div>
</Drawer>

<style>
  .head { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 16px 20px; gap: 12px; border-bottom: 1px solid var(--sail-divider); box-sizing: border-box; flex-shrink: 0; }
  .title { display: flex; align-items: center; flex: 1 1 0; min-width: 0; gap: 8px; font-size: 14px; font-weight: 600; color: var(--sail-ink-strong); }
  .body { display: flex; flex-direction: column; flex: 1 1 0; width: 100%; min-height: 0; padding: 18px 20px; gap: 16px; overflow-y: auto; box-sizing: border-box; }
  .foot { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: 12px 20px; gap: 10px; border-top: 1px solid var(--sail-divider); background: var(--sail-bg-subtle); box-sizing: border-box; flex-shrink: 0; }
  .hint { font-size: 12px; color: var(--sail-ink-muted); white-space: nowrap; }
  .acts { display: flex; align-items: center; gap: 8px; }
</style>
