<script lang="ts">
  // renderClientRowIdentity: brand icon, name, "reveal config" arrow, optional extra (subtitle).
  import type { Snippet } from 'svelte'
  import { revealClient } from '$data/clients'
  import { toast } from '@mcp-gateway/ui/core/toast.svelte'
  import { t } from '@mcp-gateway/ui/core/i18n'
  import ClientIcon from '$lib/ClientIcon.svelte'
  import { pathArrow } from '$lib/clientIcons'
  let { id, name, path, extra }: { id: string; name: string; path: string; extra?: Snippet } = $props()
</script>

<div class="identity">
  <ClientIcon {id} size={24} />
  <span class="name ellipsis">{name}</span>
  <button class="reveal" type="button" onclick={()=>revealClient(id,path).catch(e=>toast(String(e),'danger'))} aria-label={t('ops.open-config-location-for', name)} title={path}>
    <span class="arrow">{@html pathArrow}</span>
  </button>
  {@render extra?.()}
</div>

<style>
  .identity { display: flex; align-items: center; gap: var(--sail-space-3); min-width: 0; flex: 1 1 0; }
  .name { font-size: var(--sail-text-md); font-weight: var(--sail-weight-semibold); letter-spacing: var(--sail-tracking-title); color: var(--sail-ink-strong); flex-shrink: 0; }
  .reveal {
    display: inline-flex;
    padding: 0;
    align-items: center;
    justify-content: center;
    width: var(--sail-control-h-sm);
    height: var(--sail-control-h-sm);
    border-radius: var(--sail-radius-sm);
    background: transparent;
    flex-shrink: 0;
    transition: background-color var(--sail-duration-fast) var(--sail-ease);
  }
  .reveal:hover { background: var(--sail-bg-muted); }
  .reveal:focus-visible { outline: none; box-shadow: var(--sail-focus-ring-shadow); }
  .arrow { display: inline-flex; width: 16px; height: 16px; color: var(--sail-ink-muted); }
  .arrow :global(svg) { width: 100%; height: 100%; }
</style>
