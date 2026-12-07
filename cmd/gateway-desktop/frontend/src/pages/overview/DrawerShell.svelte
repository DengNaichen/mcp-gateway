<script lang="ts">
  // ovRenderSlideDrawerShell: header / scrolling body / footer inside the shared right-side Drawer.
  import type { Snippet } from 'svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import { Button, Drawer } from '@mcp-gateway/ui/sail'
  import '@mcp-gateway/ui/styles/sail.css'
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
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: var(--sail-space-4) var(--sail-space-5);
    gap: var(--sail-space-3);
    border-bottom: 1px solid var(--sail-divider);
    flex-shrink: 0;
  }
  .title {
    display: flex;
    align-items: center;
    flex: 1 1 0;
    min-width: 0;
    gap: var(--sail-space-2);
    font-size: var(--sail-text-md);
    font-weight: var(--sail-weight-semibold);
    letter-spacing: var(--sail-tracking-title);
    color: var(--sail-ink-strong);
  }
  .body {
    display: flex;
    flex-direction: column;
    flex: 1 1 0;
    width: 100%;
    min-height: 0;
    padding: var(--sail-space-5);
    gap: var(--sail-space-4);
    overflow-y: auto;
  }
  .foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: var(--sail-space-3) var(--sail-space-5);
    gap: var(--sail-space-3);
    border-top: 1px solid var(--sail-divider);
    background: var(--sail-bg-subtle);
    flex-shrink: 0;
  }
  .hint { font-size: var(--sail-text-xs); color: var(--sail-ink-muted); white-space: nowrap; }
  .acts { display: flex; align-items: center; gap: var(--sail-space-2); }
</style>
