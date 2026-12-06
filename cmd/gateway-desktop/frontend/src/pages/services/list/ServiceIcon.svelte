<script lang="ts">
  // Service brand icon tile for the Services list prototype.
  // Uses bundled PNGs (github, linear) when available, lightweight brand SVGs
  // for common mock services, and falls back to a monogram tile.
  import Icon from '$lib/Icon.svelte'

  const bundledPngs = import.meta.glob('../../../assets/services/*.png', {
    eager: true,
    import: 'default',
  }) as Record<string, string>

  let { id, name, dotColor = '', disabled = false }: {
    id: string
    name: string
    dotColor?: string
    disabled?: boolean
  } = $props()

  const pngUrl = $derived.by(() => {
    const hit = Object.entries(bundledPngs).find(([p]) => p.endsWith(`/${id}.png`))
    return hit?.[1]
  })

  // Lightweight monochrome/brand marks for common mock services so the prototype
  // mirrors the real desktop app once market icons are cached.
  const brandSvg: Record<string, string> = {
    vercel: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 4 21 19.5H3L12 4Z"/></svg>',
    supabase: '<svg viewBox="0 0 24 24" fill="none"><path d="M13.3 20.6c-.5.7-1.6.3-1.6-.6v-6.5h7.1c1 0 1.5 1.1.9 1.9l-6.4 5.2Z" fill="#3ECF8E"/><path d="M10.7 3.4c.5-.7 1.6-.3 1.6.6v6.5H5.2c-1 0-1.5-1.1-.9-1.9l6.4-5.2Z" fill="#3ECF8E" fill-opacity=".75"/></svg>',
    notion: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"><rect x="4.5" y="4" width="15" height="16" rx="2.5"/><path d="M9 15.5V8.5l6 7V8.5" stroke-linecap="round"/></svg>',
    playwright: '<svg viewBox="0 0 24 24" fill="none"><path d="M4.5 9.5c2.2-.8 4.8-.6 6.8.4-.4 3.4-2.3 5.8-5.1 6.3-1.7-1.7-2.2-4.2-1.7-6.7Z" fill="#2EAD33"/><path d="M19.5 8.5c-2.6-.9-5.6-.6-7.9.6.5 3.9 2.7 6.7 6 7.3 2-2 2.6-4.9 1.9-7.9Z" fill="#E2574C"/></svg>',
    sentry: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4.5 4.5 17.5h4a5.5 5.5 0 0 1 5.5-5.5"/><path d="M12 4.5 19.5 17.5h-3a9 9 0 0 0-9-9"/></svg>',
    gh: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m7 9 3 3-3 3"/><path d="M12.5 15H17"/><rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/></svg>',
  }

  const svg = $derived(brandSvg[id])
  const initial = $derived(([...name.trim()][0] ?? '?').toUpperCase())
</script>

<div class="wrap" class:off={disabled}>
  <div class="tile" aria-hidden="true">
    {#if pngUrl}
      <img src={pngUrl} alt="" />
    {:else if svg}
      <span class="svg">{@html svg}</span>
    {:else if id === 'billing-api'}
      <span class="glyph"><Icon name="server" size={15} /></span>
    {:else}
      <span class="initial">{initial}</span>
    {/if}
  </div>
  {#if dotColor}
    <span class="dot" style:background={dotColor} aria-hidden="true"></span>
  {/if}
</div>

<style>
  .wrap { position: relative; display: inline-flex; flex-shrink: 0; }
  .tile { display: inline-flex; align-items: center; justify-content: center; width: 32px; height: 32px; border-radius: var(--sail-radius-md); background: var(--sail-bg-subtle); border: 1px solid var(--sail-border); color: var(--sail-ink-strong); overflow: hidden; }
  .off .tile { opacity: 0.55; }
  .tile img { width: 18px; height: 18px; object-fit: contain; }
  .svg { display: inline-flex; width: 18px; height: 18px; }
  .svg :global(svg) { width: 100%; height: 100%; }
  .glyph { display: inline-flex; color: var(--sail-ink-muted); }
  .initial { font-size: var(--sail-text-xs); font-weight: var(--sail-weight-semibold); color: var(--sail-ink-strong); }
  .dot { position: absolute; right: -2px; bottom: -2px; width: 9px; height: 9px; border-radius: var(--sail-radius-pill); border: 2px solid var(--sail-bg-surface); }
</style>
