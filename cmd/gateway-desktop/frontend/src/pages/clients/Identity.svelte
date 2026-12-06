<script lang="ts">
  // renderClientRowIdentity: brand icon, name, "reveal config" arrow, optional extra (subtitle).
  import type { Snippet } from 'svelte'
  import { revealClient } from '$data/clients'
  import { toast } from '$lib/toast.svelte'
  import { t } from '$lib/i18n'
  import ClientIcon from '$lib/ClientIcon.svelte'
  import { pathArrow } from '$lib/clientIcons'
  let { id, name, path, extra }: { id: string; name: string; path: string; extra?: Snippet } = $props()
</script>

<div class="identity">
  <ClientIcon {id} size={26} />
  <span class="name ellipsis">{name}</span>
  <button class="reveal" type="button" onclick={()=>revealClient(id,path).catch(e=>toast(String(e),'danger'))} aria-label={t('ops.open-config-location-for', name)} title={path}>
    <span class="arrow">{@html pathArrow}</span>
  </button>
  {@render extra?.()}
</div>

<style>
  .identity { display: flex; align-items: center; gap: 10px; min-width: 0; flex: 1 1 0; }
  .name { font-size: 14px; font-weight: 700; color: var(--sail-ink-strong); flex-shrink: 0; }
  .reveal { display: inline-flex; padding: 0; align-items: center; justify-content: center; width: 28px; height: 28px; border-radius: 6px; background: transparent; flex-shrink: 0; }
  .reveal:hover { background: var(--sail-bg-muted); }
  .arrow { display: inline-flex; width: 17px; height: 17px; color: var(--sail-ink-muted); }
  .arrow :global(svg) { width: 100%; height: 100%; }
</style>
